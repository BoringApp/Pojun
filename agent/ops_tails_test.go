package agent

import (
	"regexp"
	"strings"
	"testing"
)

// OPSEC P0-3 守门（docs/OPSEC痕迹治理调研-2026-11-19.md）：
// sqlmap/ffuf/gobuster/nuclei 的默认 UA 全部进 OWASP CRS 913（scanners-user-agents.data），
// PL1 基线即拦。硬尾巴里的命令模板必须显式带平台统一 UA + 时序收敛参数——
// 这里把「模板不含裸工具调用」钉成回归断言，防止后续改文案时静默回退。

func TestScannerGuidanceInjectsPlatformUA(t *testing.T) {
	if !strings.Contains(scannerFirstGuidance, DefaultTargetUserAgent) {
		t.Fatal("scannerFirstGuidance 必须内嵌平台统一 UA（与 http_request 默认同源）")
	}
	if !strings.Contains(toolOpsecGuidance, DefaultTargetUserAgent) {
		t.Fatal("toolOpsecGuidance 必须内嵌平台统一 UA")
	}
}

// TestScannerGuidanceNoBareToolCalls：每条 sqlmap 命令必须带 --user-agent 与
// 单线程慢扫参数；ffuf/gobuster/nuclei 必须带 UA 覆盖。
func TestScannerGuidanceNoBareToolCalls(t *testing.T) {
	// 取 guidance 里所有 sqlmap 命令段（反引号内的命令）。
	cmds := backtickedCommands(scannerFirstGuidance)
	var sqlmaps []string
	for _, c := range cmds {
		if strings.HasPrefix(strings.TrimSpace(c), "sqlmap ") {
			sqlmaps = append(sqlmaps, c)
		}
	}
	if len(sqlmaps) == 0 {
		t.Fatal("scannerFirstGuidance 应包含 sqlmap 命令模板")
	}
	for _, c := range sqlmaps {
		if !strings.Contains(c, `--user-agent="`) {
			t.Fatalf("sqlmap 模板缺 --user-agent（CRS 913 会按默认 UA 拦截）: %s", c)
		}
		if !strings.Contains(c, "--threads=1") || !strings.Contains(c, "--delay=1") {
			t.Fatalf("sqlmap 模板缺单线程慢扫参数（--threads=1 --delay=1）: %s", c)
		}
	}
	for _, tool := range []string{"ffuf", "nuclei"} {
		var found bool
		for _, c := range cmds {
			if strings.HasPrefix(strings.TrimSpace(c), tool+" ") {
				found = true
				if !strings.Contains(c, "User-Agent") {
					t.Fatalf("%s 模板缺 UA 覆盖: %s", tool, c)
				}
			}
		}
		if !found {
			t.Fatalf("scannerFirstGuidance 应包含 %s 命令模板", tool)
		}
	}
	var gobuster string
	for _, c := range cmds {
		if strings.HasPrefix(strings.TrimSpace(c), "gobuster ") {
			gobuster = c
		}
	}
	if gobuster == "" {
		t.Fatal("scannerFirstGuidance 应包含 gobuster 命令模板")
	}
	if !strings.Contains(gobuster, `-a "`) {
		t.Fatalf("gobuster 模板缺 -a UA 覆盖: %s", gobuster)
	}
	if !strings.Contains(gobuster, "--randomized") {
		t.Fatalf("gobuster 模板缺字典乱序（--randomized，防固定序列行为指纹）: %s", gobuster)
	}
}

// TestToolOpsecGuidanceCoversCRS913Family：dalfox/nmap 的 UA 注入口径必须在尾巴里，
// 且「明确不做」三条红线（每请求随机 UA / tamper 链 / -D 诱饵）要保持声明。
func TestToolOpsecGuidanceCoversCRS913Family(t *testing.T) {
	for _, want := range []string{"dalfox", "nmap", "--script-args http.useragent"} {
		if !strings.Contains(toolOpsecGuidance, want) {
			t.Fatalf("toolOpsecGuidance 缺 %s 口径", want)
		}
	}
	for _, want := range []string{"每请求随机 UA", "tamper", "-D"} {
		if !strings.Contains(toolOpsecGuidance, want) {
			t.Fatalf("toolOpsecGuidance 缺「明确不做」声明 %q", want)
		}
	}
	// 优先级声明：技能 references 的示例模板与本尾巴冲突时以本尾巴为准。
	if !strings.Contains(skillRoutingGuidance+toolOpsecGuidance, "优先级高于技能内模板") {
		t.Fatal("缺「优先级高于技能内模板」声明（技能示例多为裸调用，会被 CRS 913 拦）")
	}
}

// OPSEC P0-4 守门：载荷层卫生。

// TestSSRFTemplateBansPublicOastDomains：SSRF 骨架必须引导平台回连监听器，
// 并明令禁止公共回连域名（webhook.site/interact.sh 是公开指纹）。
func TestSSRFTemplateBansPublicOastDomains(t *testing.T) {
	tpl := pocTemplates["ssrf"]
	if !strings.Contains(tpl, "listener_start") {
		t.Fatal("ssrf 模板必须引导用平台回连监听器（listener_start）")
	}
	for _, banned := range []string{"webhook.site", "interact.sh", "oast."} {
		if !strings.Contains(tpl, banned) {
			t.Fatalf("ssrf 模板必须点名禁用公共回连域名 %q", banned)
		}
	}
}

// TestDefaultScriptNameNotCorrelatable：默认文件名不带时间戳——跨任务时间戳
// 模式可被外部关联（OPSEC P0-4）；随机段 + 类前缀。
func TestDefaultScriptNameNotCorrelatable(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z]+-[0-9a-f]{6}\.py$`)
	seen := map[string]bool{}
	for i := 0; i < 8; i++ {
		name := defaultScriptName("sqli")
		if !pattern.MatchString(name) {
			t.Fatalf("默认文件名 %q 不符合 <class>-<6位随机段>.py 口径", name)
		}
		seen[name] = true
	}
	if len(seen) < 6 {
		t.Fatalf("随机段熵不足，8 次只出现 %d 个不同名字", len(seen))
	}
}

// TestPocCommonHasOutputHygiene：输出卫生与中性命名纪律要随脚本正文走
// （模型改骨架时能看到）。
func TestPocCommonHasOutputHygiene(t *testing.T) {
	for _, want := range []string{"<sandbox>", "输出卫生", "中性命名"} {
		if !strings.Contains(pocCommon, want) {
			t.Fatalf("pocCommon 缺输出卫生口径 %q", want)
		}
	}
}

// backtickedCommands 抽出文本里反引号包裹的命令段（ops_tails 模板的命令都写在反引号里）。
func backtickedCommands(s string) []string {
	var out []string
	for {
		i := strings.Index(s, "`")
		if i < 0 {
			return out
		}
		s = s[i+1:]
		j := strings.Index(s, "`")
		if j < 0 {
			return out
		}
		out = append(out, s[:j])
		s = s[j+1:]
	}
}
