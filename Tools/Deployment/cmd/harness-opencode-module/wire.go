package main

import "encoding/json"

// Wire forms of the protocol messages, as the module reads and writes them. Every documented
// field of an answer is written, with an empty value when there is nothing to send.

type wireRequest struct {
	Protocol string          `json:"protocol"`
	ID       string          `json:"id"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params"`
}

type wireResponse struct {
	Protocol string         `json:"protocol"`
	ID       string         `json:"id"`
	Result   any            `json:"result,omitempty"`
	Error    *wireRespError `json:"error,omitempty"`
}

type wireRespError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// wireFieldValue carries only the fields of its kind; the others are nil and left out.
type wireFieldValue struct {
	Kind   string            `json:"kind"`
	Scalar *string           `json:"scalar,omitempty"`
	Quote  *string           `json:"quote,omitempty"`
	List   *string           `json:"list,omitempty"`
	Items  *[]wireFieldValue `json:"items,omitempty"`
	Pairs  *[]wireFieldPair  `json:"pairs,omitempty"`
}

type wireFieldPair struct {
	Key   string         `json:"key"`
	Value wireFieldValue `json:"value"`
}

type wireFrontmatterField struct {
	Key   string         `json:"key"`
	Value wireFieldValue `json:"value"`
}

// Request params.

type wireToolRequest struct {
	AgentKey     string                    `json:"agent_key"`
	Generic      []string                  `json:"generic"`
	Placeholder  string                    `json:"placeholder"`
	CustomTools  map[string][]wireMCPEntry `json:"custom_tools"`
	SkippedTools map[string]bool           `json:"skipped_tools"`
}

type wireFrontmatterRequest struct {
	AgentKey string                 `json:"agent_key"`
	Role     string                 `json:"role"`
	Source   []wireFrontmatterField `json:"source"`
	Model    wireModelSelection     `json:"model"`
}

type wireModelSelection struct {
	ModelID string `json:"model_id"`
	Origin  string `json:"origin"`
}

type wireTargetPathRequest struct {
	Kind     string `json:"kind"`
	Key      string `json:"key"`
	FileName string `json:"file_name"`
}

type wireHookPlanRequest struct {
	Bundle wireHookBundle `json:"bundle"`
}

type wireHookBundle struct {
	Key      string                     `json:"key"`
	Version  string                     `json:"version"`
	Variants map[string]wireHookVariant `json:"variants"`
}

type wireHookVariant struct {
	HarnessID    string         `json:"harness_id"`
	Supported    bool           `json:"supported"`
	Files        []wireHookFile `json:"files"`
	Registration []wireRegStep  `json:"registration"`
}

type wireHookFile struct {
	SourcePath string `json:"source_path"`
	TargetName string `json:"target_name"`
}

type wireRegStep struct {
	ID          string `json:"id"`
	TargetPath  string `json:"target_path"`
	Fragment    string `json:"fragment"`
	Performable bool   `json:"performable"`
	Instruction string `json:"instruction"`
}

// Results.

type wireHandshakeResult struct {
	Harness json.RawMessage `json:"harness"`
}

type wireInjectionsResult struct {
	Injections map[string]wireRegion `json:"injections"`
}

type wireRegion struct {
	Content string `json:"content"`
	Version string `json:"version"`
}

type wireToolResult struct {
	Fields      []wireFrontmatterField `json:"fields"`
	Resolutions []wireToolResolution   `json:"resolutions"`
	Gaps        []wireGap              `json:"gaps,omitempty"`
}

type wireToolResolution struct {
	Generic      string   `json:"generic"`
	Outcome      string   `json:"outcome"`
	HarnessTools []string `json:"harness_tools"`
}

type wireGap struct {
	Subject  string `json:"subject"`
	Detail   string `json:"detail"`
	Fragment string `json:"fragment,omitempty"`
}

type wireFrontmatterPlan struct {
	Set      []wireFrontmatterField `json:"set"`
	Remove   []string               `json:"remove"`
	KeyOrder []string               `json:"key_order"`
}

type wireTargetPathResult struct {
	Path string `json:"path"`
}

type wireHookPlanResult struct {
	Supported    bool           `json:"supported"`
	TargetDir    string         `json:"target_dir"`
	Files        []wireHookFile `json:"files"`
	Registration []wireRegStep  `json:"registration"`
}

type wireUnsupportedHookPlanResult struct {
	Supported bool   `json:"supported"`
	Reason    string `json:"reason"`
}
