package engine

import (
	"encoding/json"
	"testing"

	"base-ai-claw/internal/schema"
)

const testWorkDir = "/home/user"

func newTestInjector() *ReminderInjector {
	return &ReminderInjector{
		consecutiveFailures: make(map[string]int),
		pathFieldNames:      map[string]bool{"path": true},
		trimStringFields: map[string]bool{
			"command":  true,
			"content":  true,
			"old_text": true,
			"new_text": true,
		},
	}
}

// ==================== normalizeArgs ====================

func TestNormalizeArgs_EmptyArgs(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(""), testWorkDir)
	if string(result) != "{}" {
		t.Errorf("空参数应返回 {}, 实际: %s", result)
	}
}

func TestNormalizeArgs_NullArgs(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte("null"), testWorkDir)
	if string(result) != "{}" {
		t.Errorf("null 参数应返回 {}, 实际: %s", result)
	}
}

func TestNormalizeArgs_InvalidJSON(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte("{bad json}"), testWorkDir)
	if string(result) != "{bad json}" {
		t.Errorf("非法 JSON 应回退到 TrimSpace 原文, 实际: %s", result)
	}
}

func TestNormalizeArgs_KeyOrdering(t *testing.T) {
	a := newTestInjector().normalizeArgs([]byte(`{"b":1,"a":2}`), testWorkDir)
	b := newTestInjector().normalizeArgs([]byte(`{"a":2,"b":1}`), testWorkDir)
	if string(a) != string(b) {
		t.Errorf("不同键序应产生相同输出: a=%s b=%s", a, b)
	}
}

func TestNormalizeArgs_MinifiedVsPretty(t *testing.T) {
	a := newTestInjector().normalizeArgs([]byte(`{"path":"f"}`), testWorkDir)
	b := newTestInjector().normalizeArgs([]byte("{\n  \"path\": \"f\"\n}"), testWorkDir)
	if string(a) != string(b) {
		t.Errorf("紧凑和美化 JSON 应产生相同输出: a=%s b=%s", a, b)
	}
}

func TestNormalizeArgs_PathCleaned(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`{"path":"./foo/../foo.txt"}`), testWorkDir)
	var parsed map[string]any
	json.Unmarshal(result, &parsed)
	if parsed["path"] != "/home/user/foo.txt" {
		t.Errorf("路径应标准化为绝对路径, 实际: %s", parsed["path"])
	}
}

func TestNormalizeArgs_PathWithSpaces(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`{"path":"  foo  "}`), testWorkDir)
	var parsed map[string]any
	json.Unmarshal(result, &parsed)
	if parsed["path"] != "/home/user/foo" {
		t.Errorf("路径空白应被 Trim, 实际: %s", parsed["path"])
	}
}

func TestNormalizeArgs_AbsolutePathPreserved(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`{"path":"/etc/hosts"}`), testWorkDir)
	var parsed map[string]any
	json.Unmarshal(result, &parsed)
	if parsed["path"] != "/etc/hosts" {
		t.Errorf("绝对路径应保持不变, 实际: %s", parsed["path"])
	}
}

func TestNormalizeArgs_CommandTrimmed(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`{"command":"  ls -la  "}`), testWorkDir)
	var parsed map[string]any
	json.Unmarshal(result, &parsed)
	if parsed["command"] != "ls -la" {
		t.Errorf("command 应 TrimSpace, 实际: '%s'", parsed["command"])
	}
}

func TestNormalizeArgs_ContentTrimmed(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`{"path":"f","content":"\n\nhello\n\n"}`), testWorkDir)
	var parsed map[string]any
	json.Unmarshal(result, &parsed)
	if parsed["content"] != "hello" {
		t.Errorf("content 首尾空白应被 Trim, 实际: '%s'", parsed["content"])
	}
}

func TestNormalizeArgs_BoolUntouched(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`{"background":true}`), testWorkDir)
	var parsed map[string]any
	json.Unmarshal(result, &parsed)
	if parsed["background"] != true {
		t.Errorf("bool 应不变, 实际: %v", parsed["background"])
	}
}

func TestNormalizeArgs_NonWhitelistedFieldPreserved(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`{"custom_field":" val "}`), testWorkDir)
	var parsed map[string]any
	json.Unmarshal(result, &parsed)
	if parsed["custom_field"] != " val " {
		t.Errorf("非白名单字段应保留原值, 实际: '%s'", parsed["custom_field"])
	}
}

func TestNormalizeArgs_NestedObject(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`{"nested":{"path":"./f"}}`), testWorkDir)
	var parsed map[string]any
	json.Unmarshal(result, &parsed)
	nested := parsed["nested"].(map[string]any)
	if nested["path"] != "/home/user/f" {
		t.Errorf("嵌套 path 也应标准化, 实际: %s", nested["path"])
	}
}

func TestNormalizeArgs_ArrayOfObjects(t *testing.T) {
	result := newTestInjector().normalizeArgs([]byte(`[{"path":"./f"}]`), testWorkDir)
	var parsed []any
	json.Unmarshal(result, &parsed)
	elem := parsed[0].(map[string]any)
	if elem["path"] != "/home/user/f" {
		t.Errorf("数组中的 path 也应标准化, 实际: %s", elem["path"])
	}
}

// ==================== generateFingerprint ====================

func TestFingerprint_TrailingSpaceEquiv(t *testing.T) {
	a := newTestInjector().normalizeArgs([]byte(`{"path":"f"}`), testWorkDir)
	b := newTestInjector().normalizeArgs([]byte(`{"path":" f "}`), testWorkDir)
	fpA := generateFingerprint("read_file", a)
	fpB := generateFingerprint("read_file", b)
	if fpA != fpB {
		t.Errorf("尾随空格不应该影响指纹: %s vs %s", fpA, fpB)
	}
}

func TestFingerprint_RelativeVsAbs(t *testing.T) {
	a := newTestInjector().normalizeArgs([]byte(`{"path":"f"}`), testWorkDir)
	b := newTestInjector().normalizeArgs([]byte(`{"path":"/home/user/f"}`), testWorkDir)
	fpA := generateFingerprint("read_file", a)
	fpB := generateFingerprint("read_file", b)
	if fpA != fpB {
		t.Errorf("相对和绝对路径应产生相同指纹: %s vs %s", fpA, fpB)
	}
}

func TestFingerprint_DotDotEquiv(t *testing.T) {
	a := newTestInjector().normalizeArgs([]byte(`{"path":"a/../f"}`), testWorkDir)
	b := newTestInjector().normalizeArgs([]byte(`{"path":"f"}`), testWorkDir)
	fpA := generateFingerprint("read_file", a)
	fpB := generateFingerprint("read_file", b)
	if fpA != fpB {
		t.Errorf(".. 段解析后应等价: %s vs %s", fpA, fpB)
	}
}

func TestFingerprint_DifferentTool(t *testing.T) {
	args := newTestInjector().normalizeArgs([]byte(`{"path":"f"}`), testWorkDir)
	fpA := generateFingerprint("read_file", args)
	fpB := generateFingerprint("write_file", args)
	if fpA == fpB {
		t.Errorf("不同工具应产生不同指纹: %s == %s", fpA, fpB)
	}
}

func TestFingerprint_DifferentPath(t *testing.T) {
	a := newTestInjector().normalizeArgs([]byte(`{"path":"a.txt"}`), testWorkDir)
	b := newTestInjector().normalizeArgs([]byte(`{"path":"b.txt"}`), testWorkDir)
	fpA := generateFingerprint("read_file", a)
	fpB := generateFingerprint("read_file", b)
	if fpA == fpB {
		t.Errorf("不同路径应产生不同指纹: %s == %s", fpA, fpB)
	}
}

// ==================== CheckAndInject ====================

func makeToolCall(name string, args string) schema.ToolCall {
	return schema.ToolCall{
		ID:        "call_1",
		Name:      name,
		Arguments: json.RawMessage(args),
	}
}

func makeToolResult(isError bool) schema.ToolResult {
	return schema.ToolResult{
		Output:  "some output",
		IsError: isError,
	}
}

func TestCheckAndInject_SuccessResetsOnlyOwn(t *testing.T) {
	inj := newTestInjector()

	// 指纹 A 失败 2 次
	callA := makeToolCall("read_file", `{"path":"a.txt"}`)
	inj.CheckAndInject(callA, makeToolResult(true), testWorkDir)
	inj.CheckAndInject(callA, makeToolResult(true), testWorkDir)

	// 指纹 B 成功
	callB := makeToolCall("read_file", `{"path":"b.txt"}`)
	inj.CheckAndInject(callB, makeToolResult(false), testWorkDir)

	// 指纹 A 的计数应保持 2
	argsA := newTestInjector().normalizeArgs([]byte(`{"path":"a.txt"}`), testWorkDir)
	fpA := generateFingerprint("read_file", argsA)
	if inj.consecutiveFailures[fpA] != 2 {
		t.Errorf("B 成功后 A 的计数应保持 2, 实际: %d", inj.consecutiveFailures[fpA])
	}

	// 指纹 B 的计数应被删除
	argsB := newTestInjector().normalizeArgs([]byte(`{"path":"b.txt"}`), testWorkDir)
	fpB := generateFingerprint("read_file", argsB)
	if _, exists := inj.consecutiveFailures[fpB]; exists {
		t.Error("B 成功后其计数应被删除")
	}
}

func TestCheckAndInject_TriggersAtThreshold3(t *testing.T) {
	inj := newTestInjector()
	call := makeToolCall("read_file", `{"path":"a.txt"}`)

	inj.CheckAndInject(call, makeToolResult(true), testWorkDir) // 1
	inj.CheckAndInject(call, makeToolResult(true), testWorkDir) // 2
	msg := inj.CheckAndInject(call, makeToolResult(true), testWorkDir) // 3

	if msg == nil {
		t.Error("第 3 次连续失败应触发干预")
	}
	if msg.Role != "user" {
		t.Errorf("干预消息应为 RoleUser, 实际: %s", msg.Role)
	}
}

func TestCheckAndInject_NoTriggerAtTwo(t *testing.T) {
	inj := newTestInjector()
	call := makeToolCall("read_file", `{"path":"a.txt"}`)

	inj.CheckAndInject(call, makeToolResult(true), testWorkDir) // 1
	msg := inj.CheckAndInject(call, makeToolResult(true), testWorkDir) // 2

	if msg != nil {
		t.Error("第 2 次失败不应触发干预")
	}
}

func TestCheckAndInject_VariantNotAggregated(t *testing.T) {
	inj := newTestInjector()

	callA := makeToolCall("read_file", `{"path":"a.txt"}`)
	callB := makeToolCall("read_file", `{"path":"b.txt"}`)

	inj.CheckAndInject(callA, makeToolResult(true), testWorkDir)
	inj.CheckAndInject(callB, makeToolResult(true), testWorkDir)

	// 两个不同路径应有独立的计数器，都是 1
	argsA := newTestInjector().normalizeArgs([]byte(`{"path":"a.txt"}`), testWorkDir)
	fpA := generateFingerprint("read_file", argsA)
	argsB := newTestInjector().normalizeArgs([]byte(`{"path":"b.txt"}`), testWorkDir)
	fpB := generateFingerprint("read_file", argsB)

	if inj.consecutiveFailures[fpA] != 1 {
		t.Errorf("A 应为 1, 实际: %d", inj.consecutiveFailures[fpA])
	}
	if inj.consecutiveFailures[fpB] != 1 {
		t.Errorf("B 应为 1, 实际: %d", inj.consecutiveFailures[fpB])
	}
}

func TestCheckAndInject_MapCapReset(t *testing.T) {
	inj := newTestInjector()
	// 预填充超过 100 条
	for i := 0; i < 101; i++ {
		inj.consecutiveFailures[generateFingerprint("t", []byte{byte(i)})] = 1
	}

	call := makeToolCall("read_file", `{"path":"x.txt"}`)
	inj.CheckAndInject(call, makeToolResult(false), testWorkDir)

	// map 应被清空（成功触发上限检查，reset 后 map 只剩 0 条）
	// 然后 delete 刚成功的指纹（无操作），map 应为空
	if len(inj.consecutiveFailures) > 1 {
		t.Errorf("超限后 map 应被清空, 当前大小: %d", len(inj.consecutiveFailures))
	}
}

func TestCheckAndInject_NormalizedEquivalence(t *testing.T) {
	inj := newTestInjector()

	// 同一文件，不同写法——应归一化为同一指纹
	call1 := makeToolCall("read_file", `{"path":"a.txt"}`)
	call2 := makeToolCall("read_file", `{"path":"./a.txt"}`)

	inj.CheckAndInject(call1, makeToolResult(true), testWorkDir) // fp=1
	inj.CheckAndInject(call2, makeToolResult(true), testWorkDir) // 同一 fp=2

	// 再失败一次应触发干预
	msg := inj.CheckAndInject(call1, makeToolResult(true), testWorkDir) // fp=3

	if msg == nil {
		t.Error("不同写法的相同路径应累积计数并触发干预")
	}
}
