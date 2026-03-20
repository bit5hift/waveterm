// Copyright 2025, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/wavetermdev/waveterm/pkg/waveobj"
	"github.com/wavetermdev/waveterm/pkg/wshrpc"
	"github.com/wavetermdev/waveterm/pkg/wshrpc/wshclient"
	"github.com/wavetermdev/waveterm/pkg/wshutil"
)

var agentCmd = &cobra.Command{
	Use:               "agent [spawn|exec|read|status|list]",
	Short:             "agent orchestration commands",
	PersistentPreRunE: preRunSetupRpcClient,
}

var agentSpawnCmd = &cobra.Command{
	Use:   "spawn [term|web]",
	Short: "spawn a new block",
}

var agentSpawnTermCmd = &cobra.Command{
	Use:   "term",
	Short: "spawn a new terminal block",
	Args:  cobra.NoArgs,
	RunE:  agentSpawnTermRun,
}

var agentSpawnWebCmd = &cobra.Command{
	Use:   "web <url>",
	Short: "spawn a new web block",
	Args:  cobra.ExactArgs(1),
	RunE:  agentSpawnWebRun,
}

var agentExecCmd = &cobra.Command{
	Use:   "exec <blockid>",
	Short: "write a command to a terminal block's stdin",
	Args:  cobra.ExactArgs(1),
	RunE:  agentExecRun,
}

var agentReadCmd = &cobra.Command{
	Use:   "read <blockid>",
	Short: "read content from a block",
	Args:  cobra.ExactArgs(1),
	RunE:  agentReadRun,
}

var agentStatusCmd = &cobra.Command{
	Use:   "status <blockid>",
	Short: "get block status",
	Args:  cobra.ExactArgs(1),
	RunE:  agentStatusRun,
}

var agentListCmd = &cobra.Command{
	Use:   "list",
	Short: "list all blocks in current workspace",
	Args:  cobra.NoArgs,
	RunE:  agentListRun,
}

var (
	agentSpawnTermCmd_str   string
	agentSpawnTermCwd_str   string
	agentSpawnTermExit_bool bool
	agentSpawnTermJson_bool bool

	agentSpawnWebJson_bool bool

	agentExecCmd_str string

	agentReadLastCommand_bool bool
	agentReadLines_int        int

	agentStatusJson_bool bool

	agentListJson_bool bool
)

func init() {
	agentSpawnTermCmd.Flags().StringVar(&agentSpawnTermCmd_str, "cmd", "", "command to run in the terminal")
	agentSpawnTermCmd.Flags().StringVar(&agentSpawnTermCwd_str, "cwd", "", "working directory for the terminal")
	agentSpawnTermCmd.Flags().BoolVar(&agentSpawnTermExit_bool, "exit", false, "auto-close block when command exits successfully")
	agentSpawnTermCmd.Flags().BoolVar(&agentSpawnTermJson_bool, "json", false, "output as JSON")
	agentSpawnCmd.AddCommand(agentSpawnTermCmd)

	agentSpawnWebCmd.Flags().BoolVar(&agentSpawnWebJson_bool, "json", false, "output as JSON")
	agentSpawnCmd.AddCommand(agentSpawnWebCmd)

	agentCmd.AddCommand(agentSpawnCmd)

	agentExecCmd.Flags().StringVarP(&agentExecCmd_str, "cmd", "c", "", "command string to send to terminal stdin")
	agentExecCmd.MarkFlagRequired("cmd")
	agentCmd.AddCommand(agentExecCmd)

	agentReadCmd.Flags().BoolVar(&agentReadLastCommand_bool, "last-command", false, "get output of last command only")
	agentReadCmd.Flags().IntVar(&agentReadLines_int, "lines", 0, "return only last N lines")
	agentCmd.AddCommand(agentReadCmd)

	agentStatusCmd.Flags().BoolVar(&agentStatusJson_bool, "json", false, "output as JSON")
	agentCmd.AddCommand(agentStatusCmd)

	agentListCmd.Flags().BoolVar(&agentListJson_bool, "json", false, "output as JSON array")
	agentCmd.AddCommand(agentListCmd)

	rootCmd.AddCommand(agentCmd)
}

func agentSpawnTermRun(cmd *cobra.Command, args []string) (rtnErr error) {
	defer func() {
		sendActivity("agent-spawn-term", rtnErr == nil)
	}()

	tabId := getTabIdFromEnv()
	if tabId == "" {
		return fmt.Errorf("no WAVETERM_TABID env var set")
	}

	cwd := agentSpawnTermCwd_str
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return fmt.Errorf("getting current directory: %w", err)
		}
	}
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return fmt.Errorf("getting absolute path: %w", err)
	}

	createMeta := map[string]any{
		waveobj.MetaKey_View:       "term",
		waveobj.MetaKey_CmdCwd:     cwd,
		waveobj.MetaKey_Controller: "shell",
	}

	if agentSpawnTermCmd_str != "" {
		createMeta[waveobj.MetaKey_Controller] = "cmd"
		createMeta[waveobj.MetaKey_Cmd] = agentSpawnTermCmd_str
		createMeta[waveobj.MetaKey_CmdShell] = true
		createMeta[waveobj.MetaKey_CmdRunOnce] = true
		createMeta[waveobj.MetaKey_CmdRunOnStart] = true
		createMeta[waveobj.MetaKey_CmdClearOnStart] = true
		if agentSpawnTermExit_bool {
			createMeta[waveobj.MetaKey_CmdCloseOnExit] = true
		}
	}

	if RpcContext.Conn != "" {
		createMeta[waveobj.MetaKey_Connection] = RpcContext.Conn
	}

	createBlockData := wshrpc.CommandCreateBlockData{
		TabId: tabId,
		BlockDef: &waveobj.BlockDef{
			Meta: createMeta,
		},
		Focused: true,
	}

	oref, err := wshclient.CreateBlockCommand(RpcClient, createBlockData, nil)
	if err != nil {
		return fmt.Errorf("creating terminal block: %w", err)
	}

	if agentSpawnTermJson_bool {
		out, err := json.Marshal(map[string]string{"blockid": oref.OID})
		if err != nil {
			return fmt.Errorf("json encoding: %w", err)
		}
		WriteStdout("%s\n", string(out))
	} else {
		WriteStdout("%s\n", oref.OID)
	}
	return nil
}

func agentSpawnWebRun(cmd *cobra.Command, args []string) (rtnErr error) {
	defer func() {
		sendActivity("agent-spawn-web", rtnErr == nil)
	}()

	tabId := getTabIdFromEnv()
	if tabId == "" {
		return fmt.Errorf("no WAVETERM_TABID env var set")
	}

	createBlockData := wshrpc.CommandCreateBlockData{
		TabId: tabId,
		BlockDef: &waveobj.BlockDef{
			Meta: map[string]any{
				waveobj.MetaKey_View: "web",
				waveobj.MetaKey_Url:  args[0],
			},
		},
		Focused: true,
	}

	oref, err := wshclient.CreateBlockCommand(RpcClient, createBlockData, nil)
	if err != nil {
		return fmt.Errorf("creating web block: %w", err)
	}

	if agentSpawnWebJson_bool {
		out, err := json.Marshal(map[string]string{"blockid": oref.OID})
		if err != nil {
			return fmt.Errorf("json encoding: %w", err)
		}
		WriteStdout("%s\n", string(out))
	} else {
		WriteStdout("%s\n", oref.OID)
	}
	return nil
}

func agentExecRun(cmd *cobra.Command, args []string) (rtnErr error) {
	defer func() {
		sendActivity("agent-exec", rtnErr == nil)
	}()

	blockId := args[0]

	blockInfo, err := wshclient.BlockInfoCommand(RpcClient, blockId, &wshrpc.RpcOpts{Timeout: 5000})
	if err != nil {
		return fmt.Errorf("getting block info: %w", err)
	}
	if blockInfo.Block.Meta.GetString(waveobj.MetaKey_View, "") != "term" {
		return fmt.Errorf("block %s is not a terminal block", blockId)
	}

	input := agentExecCmd_str
	if !strings.HasSuffix(input, "\n") {
		input += "\n"
	}

	data := wshrpc.CommandTermWriteInputData{
		BlockId: blockId,
		Input:   input,
	}
	err = wshclient.TermWriteInputCommand(RpcClient, data, &wshrpc.RpcOpts{Timeout: 5000})
	if err != nil {
		return fmt.Errorf("writing input to terminal: %w", err)
	}
	return nil
}

func agentReadRun(cmd *cobra.Command, args []string) (rtnErr error) {
	defer func() {
		sendActivity("agent-read", rtnErr == nil)
	}()

	blockId := args[0]

	blockInfo, err := wshclient.BlockInfoCommand(RpcClient, blockId, &wshrpc.RpcOpts{Timeout: 5000})
	if err != nil {
		return fmt.Errorf("getting block info: %w", err)
	}

	viewType := blockInfo.Block.Meta.GetString(waveobj.MetaKey_View, "")

	switch viewType {
	case "term":
		scrollbackData := wshrpc.CommandTermGetScrollbackLinesData{
			LastCommand: agentReadLastCommand_bool,
		}
		result, err := wshclient.TermGetScrollbackLinesCommand(RpcClient, scrollbackData, &wshrpc.RpcOpts{
			Route:   wshutil.MakeFeBlockRouteId(blockId),
			Timeout: 5000,
		})
		if err != nil {
			return fmt.Errorf("getting terminal scrollback: %w", err)
		}
		lines := result.Lines
		if agentReadLines_int > 0 && len(lines) > agentReadLines_int {
			lines = lines[len(lines)-agentReadLines_int:]
		}
		output := strings.Join(lines, "\n")
		if len(lines) > 0 {
			output += "\n"
		}
		WriteStdout("%s", output)

	case "web":
		jsExpr := "document.body.innerText"
		data := wshrpc.CommandWebEvalData{
			WorkspaceId: blockInfo.WorkspaceId,
			BlockId:     blockId,
			TabId:       blockInfo.TabId,
			Expr:        jsExpr,
		}
		output, err := wshclient.WebEvalCommand(RpcClient, data, &wshrpc.RpcOpts{
			Route:   wshutil.ElectronRoute,
			Timeout: 5000,
		})
		if err != nil {
			return fmt.Errorf("reading web block content: %w", err)
		}
		lines := strings.Split(output, "\n")
		if agentReadLines_int > 0 && len(lines) > agentReadLines_int {
			lines = lines[len(lines)-agentReadLines_int:]
		}
		WriteStdout("%s\n", strings.Join(lines, "\n"))

	default:
		return fmt.Errorf("block %s has unsupported view type for read: %q", blockId, viewType)
	}

	return nil
}

type agentBlockStatus struct {
	BlockId    string `json:"blockid"`
	View       string `json:"view"`
	Controller string `json:"controller,omitempty"`
	Cmd        string `json:"cmd,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	Url        string `json:"url,omitempty"`
}

func agentStatusRun(cmd *cobra.Command, args []string) (rtnErr error) {
	defer func() {
		sendActivity("agent-status", rtnErr == nil)
	}()

	blockId := args[0]

	blockInfo, err := wshclient.BlockInfoCommand(RpcClient, blockId, &wshrpc.RpcOpts{Timeout: 5000})
	if err != nil {
		return fmt.Errorf("getting block info: %w", err)
	}

	meta := blockInfo.Block.Meta
	status := agentBlockStatus{
		BlockId:    blockId,
		View:       meta.GetString(waveobj.MetaKey_View, ""),
		Controller: meta.GetString(waveobj.MetaKey_Controller, ""),
		Cmd:        meta.GetString(waveobj.MetaKey_Cmd, ""),
		Cwd:        meta.GetString(waveobj.MetaKey_CmdCwd, ""),
		Url:        meta.GetString(waveobj.MetaKey_Url, ""),
	}

	if agentStatusJson_bool {
		out, err := json.MarshalIndent(status, "", "  ")
		if err != nil {
			return fmt.Errorf("json encoding: %w", err)
		}
		WriteStdout("%s\n", string(out))
	} else {
		WriteStdout("blockid:    %s\n", status.BlockId)
		WriteStdout("view:       %s\n", status.View)
		if status.Controller != "" {
			WriteStdout("controller: %s\n", status.Controller)
		}
		if status.Cmd != "" {
			WriteStdout("cmd:        %s\n", status.Cmd)
		}
		if status.Cwd != "" {
			WriteStdout("cwd:        %s\n", status.Cwd)
		}
		if status.Url != "" {
			WriteStdout("url:        %s\n", status.Url)
		}
	}
	return nil
}

func agentListRun(cmd *cobra.Command, args []string) (rtnErr error) {
	defer func() {
		sendActivity("agent-list", rtnErr == nil)
	}()

	workspaces, err := wshclient.WorkspaceListCommand(RpcClient, &wshrpc.RpcOpts{Timeout: 5000})
	if err != nil {
		return fmt.Errorf("listing workspaces: %w", err)
	}

	type agentListEntry struct {
		BlockId     string `json:"blockid"`
		WorkspaceId string `json:"workspaceid"`
		TabId       string `json:"tabid"`
		View        string `json:"view"`
	}

	entries := make([]agentListEntry, 0)
	for _, ws := range workspaces {
		req := wshrpc.BlocksListRequest{WorkspaceId: ws.WorkspaceData.OID}
		blocks, err := wshclient.BlocksListCommand(RpcClient, req, &wshrpc.RpcOpts{Timeout: 5000})
		if err != nil {
			WriteStderr("warning: couldn't list blocks for workspace %s: %v\n", ws.WorkspaceData.OID, err)
			continue
		}
		for _, b := range blocks {
			entries = append(entries, agentListEntry{
				BlockId:     b.BlockId,
				WorkspaceId: b.WorkspaceId,
				TabId:       b.TabId,
				View:        b.Meta.GetString(waveobj.MetaKey_View, ""),
			})
		}
	}

	if agentListJson_bool {
		out, err := json.MarshalIndent(entries, "", "  ")
		if err != nil {
			return fmt.Errorf("json encoding: %w", err)
		}
		WriteStdout("%s\n", string(out))
		return nil
	}

	if len(entries) == 0 {
		WriteStdout("no blocks found\n")
		return nil
	}

	w := tabwriter.NewWriter(WrappedStdout, 0, 0, 2, ' ', 0)
	defer w.Flush()
	fmt.Fprintf(w, "BLOCK ID\tVIEW\tWORKSPACE\tTAB\n")
	for _, e := range entries {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.BlockId, e.View, e.WorkspaceId, e.TabId)
	}
	return nil
}
