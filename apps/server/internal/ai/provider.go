package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Provider is NCS-owned. Future adapters must preserve cancellation and never execute tools.
type Provider interface {
	Stream(context.Context, Config, string, []Message, func(string) error) error
}

type ChatProvider struct {
	client *http.Client
}

func NewChatProvider() *ChatProvider {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // Do not bypass endpoint approval through an ambient proxy.
	transport.DialContext = publicDial
	transport.ResponseHeaderTimeout = 20 * time.Second
	return &ChatProvider{client: &http.Client{
		Transport: transport,
		Timeout:   90 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("provider redirects are disabled")
		},
	}}
}

func publicIP(ip net.IP) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	// Also exclude non-public shared, benchmarking and reserved ranges.
	for _, cidr := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001:db8::/32", "64:ff9b::/96", "2002::/16", "::/96",
	} {
		_, block, _ := net.ParseCIDR(cidr)
		if block.Contains(ip) {
			return false
		}
	}
	return true
}

func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("provider DNS failed")
	}
	for _, ip := range ips {
		if !publicIP(ip.IP) {
			return nil, errors.New("private provider addresses are disabled")
		}
	}
	// Dial the approved address itself, avoiding a second DNS resolution/rebinding.
	var last error
	for _, ip := range ips {
		conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

func ValidateConfig(c Config, allowed string) error {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("use a full HTTPS endpoint without credentials, query or fragment")
	}
	if strings.TrimSpace(allowed) == "" {
		allowed = "api.openai.com"
	}
	found := false
	for _, host := range strings.Split(allowed, ",") {
		if strings.EqualFold(u.Host, strings.TrimSpace(host)) {
			found = true
		}
	}
	if !found {
		return errors.New("endpoint host is not approved by the NCS administrator")
	}
	if len(c.Endpoint) > 2048 || strings.TrimSpace(c.Model) == "" || len(c.Model) > 200 {
		return errors.New("endpoint or model is invalid")
	}
	return nil
}

func (p *ChatProvider) Stream(ctx context.Context, c Config, key string, messages []Message, emit func(string) error) error {
	body, err := json.Marshal(chatRequest{
		Model: c.Model, Messages: messages, Stream: true, MaxCompletionTokens: 2048,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid provider request")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := p.client.Do(req)
	if err != nil {
		return errors.New("provider connection failed or timed out")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("provider returned HTTP %d; check endpoint, model, credentials or quota", resp.StatusCode)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		return errors.New("provider did not return an SSE stream")
	}
	return readStream(ctx, resp.Body, emit)
}

// Decode SSE event boundaries rather than assuming one network chunk is one JSON object.
func readStream(ctx context.Context, body io.Reader, emit func(string) error) error {
	scanner := bufio.NewScanner(io.LimitReader(body, 4<<20))
	scanner.Buffer(make([]byte, 4096), 256<<10)
	var data []string
	total, frameSize := 0, 0
	finished, done := false, false
	dispatch := func() error {
		if len(data) == 0 {
			return nil
		}
		payload := strings.Join(data, "\n")
		data = nil
		frameSize = 0
		if payload == "[DONE]" {
			done = true
			return nil
		}
		var chunk streamChunk
		if json.Unmarshal([]byte(payload), &chunk) != nil {
			return errors.New("invalid provider stream")
		}
		if chunk.Error != nil {
			return errors.New("provider reported a streaming error")
		}
		for _, choice := range chunk.Choices {
			if choice.Index != 0 {
				continue
			}
			if choice.FinishReason != nil {
				if *choice.FinishReason != "stop" {
					return errors.New("provider response incomplete or unsupported; shorten the request or change model")
				}
				finished = true
			}
			if choice.Delta.Content != "" {
				total += len(choice.Delta.Content)
				if total > 128<<10 {
					return errors.New("provider output limit reached")
				}
				if err := emit(choice.Delta.Content); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := scanner.Text()
		if line == "" {
			if err := dispatch(); err != nil {
				return err
			}
			if done {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			frameSize += len(line)
			if frameSize > 256<<10 {
				return errors.New("provider event limit reached")
			}
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if scanner.Err() != nil {
		return errors.New("provider stream read failed")
	}
	if err := dispatch(); err != nil {
		return err
	}
	if !finished || total == 0 {
		return errors.New("provider stream ended without a complete answer")
	}
	return nil
}
