// Copyright 2025, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/wavetermdev/waveterm/pkg/waveobj"
	"github.com/wavetermdev/waveterm/pkg/wshrpc"
	"github.com/wavetermdev/waveterm/pkg/wshrpc/wshclient"
	"github.com/wavetermdev/waveterm/pkg/wshutil"
)

var webCmd = &cobra.Command{
	Use:               "web [open|get|set]",
	Short:             "web commands",
	PersistentPreRunE: preRunSetupRpcClient,
}

var webOpenCmd = &cobra.Command{
	Use:   "open url",
	Short: "open a url a web widget",
	Args:  cobra.ExactArgs(1),
	RunE:  webOpenRun,
}

var webGetCmd = &cobra.Command{
	Use:   "get [--inner] [--all] [--json] css-selector",
	Short: "get the html for a css selector",
	Args:  cobra.ExactArgs(1),
	RunE:  webGetRun,
}

var webEvalCmd = &cobra.Command{
	Use:   "eval [expr]",
	Short: "execute javascript in a web block",
	Args:  cobra.ExactArgs(1),
	RunE:  webEvalRun,
}

var webSnapshotCmd = &cobra.Command{
	Use:   "snapshot",
	Short: "get text content of a web block",
	Args:  cobra.NoArgs,
	RunE:  webSnapshotRun,
}

var webClickCmd = &cobra.Command{
	Use:   "click <selector>",
	Short: "click an element in a web block",
	Args:  cobra.ExactArgs(1),
	RunE:  webClickRun,
}

var webFillCmd = &cobra.Command{
	Use:   "fill <selector> <value>",
	Short: "fill an input element in a web block",
	Args:  cobra.ExactArgs(2),
	RunE:  webFillRun,
}

var webNavigateCmd = &cobra.Command{
	Use:   "navigate <url>",
	Short: "navigate a web block to a url",
	Args:  cobra.ExactArgs(1),
	RunE:  webNavigateRun,
}

var webWaitforCmd = &cobra.Command{
	Use:   "waitfor <condition>",
	Short: "wait for a condition in a web block (selector, text:xxx, url:xxx)",
	Args:  cobra.ExactArgs(1),
	RunE:  webWaitforRun,
}

var webScrollCmd = &cobra.Command{
	Use:   "scroll <down|up|top|bottom|selector>",
	Short: "scroll in a web block",
	Args:  cobra.ExactArgs(1),
	RunE:  webScrollRun,
}

var webScreenshotCmd = &cobra.Command{
	Use:   "screenshot",
	Short: "capture a screenshot of a web block",
	Args:  cobra.NoArgs,
	RunE:  webScreenshotRun,
}

var webGetInner bool
var webGetAll bool
var webGetJson bool
var webOpenMagnified bool
var webOpenReplaceBlock string
var webSnapshotHtml bool
var webWaitforTimeout int
var webScreenshotOutput string

func init() {
	webOpenCmd.Flags().BoolVarP(&webOpenMagnified, "magnified", "m", false, "open view in magnified mode")
	webOpenCmd.Flags().StringVarP(&webOpenReplaceBlock, "replace", "r", "", "replace block")
	webCmd.AddCommand(webOpenCmd)
	webGetCmd.Flags().BoolVarP(&webGetInner, "inner", "", false, "get inner html (instead of outer)")
	webGetCmd.Flags().BoolVarP(&webGetAll, "all", "", false, "get all matches (querySelectorAll)")
	webGetCmd.Flags().BoolVarP(&webGetJson, "json", "", false, "output as json")
	webCmd.AddCommand(webGetCmd)
	webSnapshotCmd.Flags().BoolVarP(&webSnapshotHtml, "html", "", false, "get full outer html instead of text content")
	webCmd.AddCommand(webEvalCmd)
	webCmd.AddCommand(webSnapshotCmd)
	webCmd.AddCommand(webClickCmd)
	webCmd.AddCommand(webFillCmd)
	webCmd.AddCommand(webNavigateCmd)
	webWaitforCmd.Flags().IntVar(&webWaitforTimeout, "timeout", 10000, "timeout in milliseconds")
	webCmd.AddCommand(webWaitforCmd)
	webCmd.AddCommand(webScrollCmd)
	webScreenshotCmd.Flags().StringVarP(&webScreenshotOutput, "output", "o", "", "output file path (default: stdout as base64)")
	webCmd.AddCommand(webScreenshotCmd)
	rootCmd.AddCommand(webCmd)
}

// escapeJsString escapes a string for safe embedding inside a JS double-quoted string literal.
func escapeJsString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\t", "\\t")
	return s
}

// webEvalExec resolves the current block, validates it is a web block, and executes jsExpr via WebEvalCommand.
func webEvalExec(jsExpr string, timeout int64) (string, error) {
	fullORef, err := resolveBlockArg()
	if err != nil {
		return "", fmt.Errorf("resolving blockid: %w", err)
	}
	blockInfo, err := wshclient.BlockInfoCommand(RpcClient, fullORef.OID, nil)
	if err != nil {
		return "", fmt.Errorf("getting block info: %w", err)
	}
	if blockInfo.Block.Meta.GetString(waveobj.MetaKey_View, "") != "web" {
		return "", fmt.Errorf("block %s is not a web block", fullORef.OID)
	}
	if timeout <= 0 {
		timeout = 5000
	}
	data := wshrpc.CommandWebEvalData{
		WorkspaceId: blockInfo.WorkspaceId,
		BlockId:     fullORef.OID,
		TabId:       blockInfo.TabId,
		Expr:        jsExpr,
	}
	output, err := wshclient.WebEvalCommand(RpcClient, data, &wshrpc.RpcOpts{
		Route:   wshutil.ElectronRoute,
		Timeout: timeout,
	})
	if err != nil {
		return "", err
	}
	return output, nil
}

func webGetRun(cmd *cobra.Command, args []string) error {
	fullORef, err := resolveBlockArg()
	if err != nil {
		return fmt.Errorf("resolving blockid: %w", err)
	}
	blockInfo, err := wshclient.BlockInfoCommand(RpcClient, fullORef.OID, nil)
	if err != nil {
		return fmt.Errorf("getting block info: %w", err)
	}
	if blockInfo.Block.Meta.GetString(waveobj.MetaKey_View, "") != "web" {
		return fmt.Errorf("block %s is not a web block", fullORef.OID)
	}
	data := wshrpc.CommandWebSelectorData{
		WorkspaceId: blockInfo.WorkspaceId,
		BlockId:     fullORef.OID,
		TabId:       blockInfo.TabId,
		Selector:    args[0],
		Opts: &wshrpc.WebSelectorOpts{
			Inner: webGetInner,
			All:   webGetAll,
		},
	}
	output, err := wshclient.WebSelectorCommand(RpcClient, data, &wshrpc.RpcOpts{
		Route:   wshutil.ElectronRoute,
		Timeout: 5000,
	})
	if err != nil {
		return err
	}
	if webGetJson {
		barr, err := json.MarshalIndent(output, "", "  ")
		if err != nil {
			return fmt.Errorf("json encoding: %w", err)
		}
		WriteStdout("%s\n", string(barr))
	} else {
		for _, item := range output {
			WriteStdout("%s\n", item)
		}
	}
	return nil
}

func webEvalRun(cmd *cobra.Command, args []string) error {
	output, err := webEvalExec(args[0], 5000)
	if err != nil {
		return err
	}
	WriteStdout("%s\n", output)
	return nil
}

func webSnapshotRun(cmd *cobra.Command, args []string) error {
	expr := "document.body.innerText"
	if webSnapshotHtml {
		expr = "document.documentElement.outerHTML"
	}
	output, err := webEvalExec(expr, 5000)
	if err != nil {
		return err
	}
	WriteStdout("%s\n", output)
	return nil
}

func webClickRun(cmd *cobra.Command, args []string) error {
	sel := escapeJsString(args[0])
	js := fmt.Sprintf(
		`(()=>{const el=document.querySelector("%s"); if(!el) throw new Error("element not found: %s"); el.click(); return "clicked";})()`,
		sel, sel,
	)
	output, err := webEvalExec(js, 5000)
	if err != nil {
		return err
	}
	WriteStdout("%s\n", output)
	return nil
}

func webFillRun(cmd *cobra.Command, args []string) error {
	sel := escapeJsString(args[0])
	val := escapeJsString(args[1])
	js := fmt.Sprintf(
		`(()=>{const el=document.querySelector("%s"); if(!el) throw new Error("element not found: %s"); el.focus(); el.value="%s"; el.dispatchEvent(new Event('input',{bubbles:true})); el.dispatchEvent(new Event('change',{bubbles:true})); return "filled";})()`,
		sel, sel, val,
	)
	output, err := webEvalExec(js, 5000)
	if err != nil {
		return err
	}
	WriteStdout("%s\n", output)
	return nil
}

func webNavigateRun(cmd *cobra.Command, args []string) error {
	url := escapeJsString(args[0])
	js := fmt.Sprintf(`window.location.href="%s"; "navigating"`, url)
	output, err := webEvalExec(js, 5000)
	if err != nil {
		return err
	}
	WriteStdout("%s\n", output)
	return nil
}

func webWaitforRun(cmd *cobra.Command, args []string) error {
	condition := args[0]
	timeoutMs := int64(webWaitforTimeout)
	if timeoutMs <= 0 {
		timeoutMs = 10000
	}

	var jsCondition string
	rawCondition := escapeJsString(condition)

	if strings.HasPrefix(condition, "text:") {
		text := escapeJsString(condition[len("text:"):])
		jsCondition = fmt.Sprintf(`document.body.innerText.includes("%s")`, text)
	} else if strings.HasPrefix(condition, "url:") {
		url := escapeJsString(condition[len("url:"):])
		jsCondition = fmt.Sprintf(`window.location.href.includes("%s")`, url)
	} else if strings.HasPrefix(condition, "selector:") {
		sel := escapeJsString(condition[len("selector:"):])
		jsCondition = fmt.Sprintf(`document.querySelector("%s") !== null`, sel)
	} else {
		sel := escapeJsString(condition)
		jsCondition = fmt.Sprintf(`document.querySelector("%s") !== null`, sel)
	}

	js := fmt.Sprintf(
		`new Promise(function(resolve,reject){var start=Date.now();function check(){try{if(%s){return resolve("found")}if(Date.now()-start>%d){return reject(new Error("timeout waiting for: %s"))}setTimeout(check,200)}catch(e){reject(e)}};check()})`,
		jsCondition, timeoutMs, rawCondition,
	)

	output, err := webEvalExec(js, timeoutMs+2000)
	if err != nil {
		return err
	}
	WriteStdout("%s\n", output)
	return nil
}

func webScrollRun(cmd *cobra.Command, args []string) error {
	arg := args[0]
	var js string
	switch arg {
	case "down":
		js = `window.scrollBy(0, window.innerHeight); "scrolled down"`
	case "up":
		js = `window.scrollBy(0, -window.innerHeight); "scrolled up"`
	case "top":
		js = `window.scrollTo(0, 0); "scrolled to top"`
	case "bottom":
		js = `window.scrollTo(0, document.body.scrollHeight); "scrolled to bottom"`
	default:
		sel := escapeJsString(arg)
		js = fmt.Sprintf(`document.querySelector("%s")?.scrollIntoView({behavior:'smooth'}); "scrolled to element"`, sel)
	}
	output, err := webEvalExec(js, 5000)
	if err != nil {
		return err
	}
	WriteStdout("%s\n", output)
	return nil
}

func webScreenshotRun(cmd *cobra.Command, args []string) error {
	fullORef, err := resolveBlockArg()
	if err != nil {
		return fmt.Errorf("resolving blockid: %w", err)
	}
	blockInfo, err := wshclient.BlockInfoCommand(RpcClient, fullORef.OID, nil)
	if err != nil {
		return fmt.Errorf("getting block info: %w", err)
	}
	if blockInfo.Block.Meta.GetString(waveobj.MetaKey_View, "") != "web" {
		return fmt.Errorf("block %s is not a web block", fullORef.OID)
	}
	data := wshrpc.CommandWebEvalData{
		WorkspaceId: blockInfo.WorkspaceId,
		BlockId:     fullORef.OID,
		TabId:       blockInfo.TabId,
		Expr:        "__screenshot__",
	}
	screenshotB64, err := wshclient.WebScreenshotCommand(RpcClient, data, &wshrpc.RpcOpts{
		Route:   wshutil.ElectronRoute,
		Timeout: 30000,
	})
	if err != nil {
		return fmt.Errorf("capturing screenshot: %w", err)
	}
	if webScreenshotOutput != "" {
		imgBytes, err := base64.StdEncoding.DecodeString(screenshotB64)
		if err != nil {
			return fmt.Errorf("decoding screenshot: %w", err)
		}
		if err := os.WriteFile(webScreenshotOutput, imgBytes, 0644); err != nil {
			return fmt.Errorf("writing screenshot to %s: %w", webScreenshotOutput, err)
		}
		WriteStdout("screenshot saved to %s\n", webScreenshotOutput)
	} else {
		WriteStdout("%s\n", screenshotB64)
	}
	return nil
}

func webOpenRun(cmd *cobra.Command, args []string) (rtnErr error) {
	defer func() {
		sendActivity("web", rtnErr == nil)
	}()

	var replaceBlockORef *waveobj.ORef
	if webOpenReplaceBlock != "" {
		var err error
		replaceBlockORef, err = resolveSimpleId(webOpenReplaceBlock)
		if err != nil {
			return fmt.Errorf("resolving -r blockid: %w", err)
		}
	}
	if replaceBlockORef != nil && webOpenMagnified {
		return fmt.Errorf("cannot use --replace and --magnified together")
	}

	tabId := getTabIdFromEnv()
	if tabId == "" {
		return fmt.Errorf("no WAVETERM_TABID env var set")
	}

	wshCmd := wshrpc.CommandCreateBlockData{
		TabId: tabId,
		BlockDef: &waveobj.BlockDef{
			Meta: map[string]any{
				waveobj.MetaKey_View: "web",
				waveobj.MetaKey_Url:  args[0],
			},
		},
		Magnified: webOpenMagnified,
		Focused:   true,
	}
	if replaceBlockORef != nil {
		wshCmd.TargetBlockId = replaceBlockORef.OID
		wshCmd.TargetAction = wshrpc.CreateBlockAction_Replace
	}
	oref, err := wshclient.CreateBlockCommand(RpcClient, wshCmd, nil)
	if err != nil {
		return fmt.Errorf("creating block: %w", err)
	}
	WriteStdout("created block %s\n", oref)
	return nil
}
