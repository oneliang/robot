package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/oneliang/robot/internal/mcp"
	"github.com/oneliang/robot/internal/tool"
)

// handleMCPCommand handles /mcp REPL commands.
// Commands:
//   /mcp add <name> -- <command> [args...]  - Add and start server
//   /mcp list                              - List configured servers
//   /mcp remove <name>                     - Remove server
//   /mcp status [name]                     - Show server status
//   /mcp reload                            - Reload all servers
func handleMCPCommand(ctx context.Context, input string, mcpManager *mcp.Manager, registry *tool.Registry, shell tool.Tool) {
	if mcpManager == nil {
		fmt.Println("\033[31m⚠️  MCP not configured\033[0m")
		return
	}

	// Parse command
	parts := strings.Fields(input)
	if len(parts) < 2 {
		fmt.Println("\033[31m⚠️  Usage: /mcp <command> [args...]\033[0m")
		fmt.Println("Commands: add, list, remove, status, reload")
		return
	}

	cmd := parts[1]
	args := parts[2:]

	switch cmd {
	case "add":
		handleMCPAdd(ctx, args, mcpManager, registry, shell)
	case "list":
		handleMCPList(mcpManager)
	case "remove":
		handleMCPRemove(ctx, args, mcpManager, registry, shell)
	case "status":
		handleMCPStatus(ctx, args, mcpManager)
	case "reload":
		handleMCPReload(ctx, mcpManager, registry, shell)
	default:
		fmt.Printf("\033[31m⚠️  Unknown command: %s\033[0m\n", cmd)
		fmt.Println("Commands: add, list, remove, status, reload")
	}
}

func handleMCPAdd(ctx context.Context, args []string, mcpManager *mcp.Manager, registry *tool.Registry, shell tool.Tool) {
	if len(args) < 1 {
		fmt.Println("\033[31m⚠️  Usage: /mcp add <name> -- <command> [args...]\033[0m")
		return
	}

	// Find "--" separator
	sepIdx := -1
	for i, arg := range args {
		if arg == "--" {
			sepIdx = i
			break
		}
	}

	if sepIdx < 1 {
		fmt.Println("\033[31m⚠️  Usage: /mcp add <name> -- <command> [args...]\033[0m")
		fmt.Println("Example: /mcp add filesystem -- npx -y @modelcontextprotocol/server-filesystem /path")
		return
	}

	name := args[0]
	command := ""
	cmdArgs := []string{}

	if sepIdx+1 < len(args) {
		command = args[sepIdx+1]
		cmdArgs = args[sepIdx+2:]
	}

	if command == "" {
		fmt.Println("\033[31m⚠️  Command required after --\033[0m")
		return
	}

	// Create server config
	cfg := mcp.ServerConfig{
		Command: command,
		Args:    cmdArgs,
		Env:     map[string]string{},
	}

	// Add and start server
	tools, err := mcpManager.AddServer(ctx, name, cfg)
	if err != nil {
		fmt.Printf("\033[31m❌ Failed to add server: %s\033[0m\n", err)
		return
	}

	// Reload registry to pick up new tools
	if err := registry.Load(shell); err != nil {
		fmt.Printf("\033[31m❌ Failed to reload registry: %s\033[0m\n", err)
		return
	}

	fmt.Printf("\033[32m✅ Server '%s' added with %d tools\033[0m\n", name, len(tools))
	for _, t := range tools {
		fmt.Printf("   - %s\n", t.Name())
	}
}

func handleMCPList(mcpManager *mcp.Manager) {
	servers := mcpManager.ListServers()
	if len(servers) == 0 {
		fmt.Println("\033[33mNo MCP servers configured\033[0m")
		fmt.Println("Add one with: /mcp add <name> -- <command> [args...]")
		return
	}

	fmt.Println("\033[36mMCP Servers:\033[0m")
	for _, srv := range servers {
		statusColor := "\033[32m" // green for running
		if srv.Status != "running" {
			statusColor = "\033[33m" // yellow for stopped
		}
		fmt.Printf("%s[%s]%s %s (%s", statusColor, srv.Status, "\033[0m", srv.Name, srv.Command)
		if len(srv.Args) > 0 {
			fmt.Printf(" %s", strings.Join(srv.Args, " "))
		}
		fmt.Printf(")")
		if srv.ToolCount > 0 {
			fmt.Printf(" - %d tools", srv.ToolCount)
		}
		fmt.Println()
	}
}

func handleMCPRemove(ctx context.Context, args []string, mcpManager *mcp.Manager, registry *tool.Registry, shell tool.Tool) {
	if len(args) < 1 {
		fmt.Println("\033[31m⚠️  Usage: /mcp remove <name>\033[0m")
		return
	}

	name := args[0]

	// Remove server
	if err := mcpManager.RemoveServer(ctx, name); err != nil {
		fmt.Printf("\033[31m❌ Failed to remove server: %s\033[0m\n", err)
		return
	}

	// Reload registry
	if err := registry.Load(shell); err != nil {
		fmt.Printf("\033[31m❌ Failed to reload registry: %s\033[0m\n", err)
		return
	}

	fmt.Printf("\033[32m✅ Server '%s' removed\033[0m\n", name)
}

func handleMCPStatus(ctx context.Context, args []string, mcpManager *mcp.Manager) {
	if len(args) < 1 {
		// Show all servers
		servers := mcpManager.ListServers()
		if len(servers) == 0 {
			fmt.Println("\033[33mNo MCP servers configured\033[0m")
			return
		}
		fmt.Println("\033[36mMCP Server Status:\033[0m")
		for _, srv := range servers {
			printServerInfo(srv)
		}
		return
	}

	// Show specific server
	name := args[0]
	srv := mcpManager.ServerInfoForNameWithTimeout(name, mcp.DefaultTimeout)
	if srv.Name == "" {
		fmt.Printf("\033[31m⚠️  Server '%s' not found\033[0m\n", name)
		return
	}
	printServerInfo(srv)
}

func handleMCPReload(ctx context.Context, mcpManager *mcp.Manager, registry *tool.Registry, shell tool.Tool) {
	tools, err := mcpManager.Reload(ctx)
	if err != nil {
		fmt.Printf("\033[31m❌ Failed to reload: %s\033[0m\n", err)
		return
	}

	// Reload registry
	if err := registry.Load(shell); err != nil {
		fmt.Printf("\033[31m❌ Failed to reload registry: %s\033[0m\n", err)
		return
	}

	fmt.Printf("\033[32m✅ Reloaded MCP servers (%d tools)\033[0m\n", len(tools))
}

func printServerInfo(srv mcp.ServerInfo) {
	statusColor := "\033[32m" // green for running
	if srv.Status == "stopped" {
		statusColor = "\033[33m" // yellow
	} else if srv.Status == "error" || srv.Status == "crashed" {
		statusColor = "\033[31m" // red
	}

	fmt.Printf("%s[%s]%s %s\033[0m\n", statusColor, srv.Status, "\033[0m", srv.Name)
	fmt.Printf("   Command: %s", srv.Command)
	if len(srv.Args) > 0 {
		fmt.Printf(" %s", strings.Join(srv.Args, " "))
	}
	fmt.Println()
	if srv.ToolCount > 0 {
		fmt.Printf("   Tools:   %d\n", srv.ToolCount)
	}
	if srv.Error != "" {
		fmt.Printf("   Error:   \033[31m%s\033[0m\n", srv.Error)
	}
	if !srv.LastSeen.IsZero() {
		fmt.Printf("   Last:    %s\n", srv.LastSeen.Format("2006-01-02 15:04:05"))
	}
}