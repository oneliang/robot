// Package engine provides conversation persistence.
package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/oneliang/AgentProjects/robot/internal/provider"
)

// Conversation represents a saved conversation session.
type Conversation struct {
	Messages  []provider.Message `json:"messages"`
	Timestamp time.Time          `json:"timestamp"`
	Workspace string             `json:"workspace,omitempty"`
}

// ConversationFile is the default filename for saved conversations.
const ConversationFile = "conversation.json"

// LoadConversation reads a conversation from the workspace's .robot directory.
// Returns nil if the file doesn't exist or is invalid.
func LoadConversation(workDir string) *Conversation {
	path := filepath.Join(workDir, ".robot", ConversationFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var conv Conversation
	if err := json.Unmarshal(data, &conv); err != nil {
		return nil
	}

	return &conv
}

// SaveConversation writes a conversation to the workspace's .robot directory.
// Filters out tool_result blocks before saving (they can be re-executed).
func SaveConversation(workDir string, messages []provider.Message) error {
	// Filter out tool_result blocks
	filtered := filterMessages(messages)

	conv := Conversation{
		Messages:  filtered,
		Timestamp: time.Now(),
		Workspace: workDir,
	}

	data, err := json.MarshalIndent(conv, "", "  ")
	if err != nil {
		return err
	}

	// Ensure .robot directory exists
	robotDir := filepath.Join(workDir, ".robot")
	if err := os.MkdirAll(robotDir, 0o755); err != nil {
		return err
	}

	path := filepath.Join(robotDir, ConversationFile)
	return os.WriteFile(path, data, 0o644)
}

// ClearConversation clears the saved conversation by writing an empty one.
// This keeps the file but removes all messages.
func ClearConversation(workDir string) error {
	// Save an empty conversation (no messages)
	conv := Conversation{
		Messages:  []provider.Message{},
		Timestamp: time.Now(),
		Workspace: workDir,
	}

	data, err := json.MarshalIndent(conv, "", "  ")
	if err != nil {
		return err
	}

	robotDir := filepath.Join(workDir, ".robot")
	if err := os.MkdirAll(robotDir, 0o755); err != nil {
		return err
	}

	path := filepath.Join(robotDir, ConversationFile)
	return os.WriteFile(path, data, 0o644)
}

// filterMessages removes tool_result blocks from messages.
// Tool results are transient and can be re-executed on resume.
// Review prompts are kept because they're part of the conversation flow.
func filterMessages(messages []provider.Message) []provider.Message {
	result := make([]provider.Message, 0, len(messages))

	for _, msg := range messages {
		filteredBlocks := make([]provider.ContentBlock, 0, len(msg.Blocks))
		for _, block := range msg.Blocks {
			// Skip tool_result blocks
			if block.BlockType() != "tool_result" {
				filteredBlocks = append(filteredBlocks, block)
			}
		}

		// Only include message if it has non-empty blocks after filtering
		if len(filteredBlocks) > 0 {
			result = append(result, provider.Message{
				Role:   msg.Role,
				Blocks: filteredBlocks,
			})
		}
	}

	return result
}

// MessageCount returns the number of messages in a conversation.
func (c *Conversation) MessageCount() int {
	return len(c.Messages)
}

// FormatTimestamp returns a human-readable timestamp string.
func (c *Conversation) FormatTimestamp() string {
	if c.Timestamp.IsZero() {
		return "unknown"
	}
	return c.Timestamp.Format("2006-01-02 15:04")
}