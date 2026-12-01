// Copyright 2025, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0
// Modified for NCS: text-only subset of Wave openaichat-types.go; no Wave dependencies.
package ai

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model               string    `json:"model"`
	Messages            []Message `json:"messages"`
	Stream              bool      `json:"stream"`
	MaxCompletionTokens int       `json:"max_completion_tokens,omitempty"`
}

type streamChunk struct {
	Choices []streamChoice `json:"choices"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type streamChoice struct {
	Index        int          `json:"index"`
	Delta        contentDelta `json:"delta"`
	FinishReason *string      `json:"finish_reason"`
}

type contentDelta struct {
	Content string `json:"content,omitempty"`
}
