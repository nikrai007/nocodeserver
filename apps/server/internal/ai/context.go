package ai

import (
 "encoding/json"
 "errors"
 "time"
)

// ContextSnapshot is explicit user-shared data, never authority for tool execution.
type ContextSnapshot struct {
 Version int `json:"version"`
 ServerID string `json:"serverId"`
 ServerLabel string `json:"serverLabel"`
 Source string `json:"source"`
 CapturedAt string `json:"capturedAt"`
 Text string `json:"text"`
 Notes string `json:"notes"`
 OS string `json:"os,omitempty"`
 Shell string `json:"shell,omitempty"`
 Path string `json:"path,omitempty"`
}

func (s *ContextSnapshot) Validate(target string) error {
 if s.Version != 1 || s.ServerID != target { return errors.New("context target does not match this chat") }
 switch s.Source {
 case "manual", "terminal-selection", "editor-selection":
 default: return errors.New("invalid context provenance")
 }
 if _, err := time.Parse(time.RFC3339Nano, s.CapturedAt); err != nil { return errors.New("invalid context timestamp") }
 raw, err := json.Marshal(s)
 if err != nil || len(raw) > 16000 { return errors.New("shared context exceeds 16 KB") }
 return nil
}
