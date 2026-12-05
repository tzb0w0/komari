package utils

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/komari-monitor/komari/database/dbcore"
	"github.com/komari-monitor/komari/database/models"
	"github.com/komari-monitor/komari/internal/config"
)

// 线路检测 IP：与监控任务的 target 解耦。
// 监控目标常是 CDN 域名或业务端口，路径只有几跳、落地在省级 AS，
// 判不出骨干线路；线路探测固定走这里配置的运营商 IP。
const (
	defaultRouteTelecom = "202.96.128.86" // 广东电信
	defaultRouteUnicom  = "210.21.196.6"  // 广东联通
	defaultRouteMobile  = "211.136.192.6" // 广东移动
)

type routeProbeSettings struct {
	at      time.Time
	telecom string
	unicom  string
	mobile  string
}

var (
	routeProbeMu  sync.Mutex
	routeProbeCur routeProbeSettings
	routeProbeTTL = time.Minute
)

// routeProbeIPs 从当前主题设置里读三条线路检测 IP，读不到就用广东三网默认值。
func routeProbeIPs() (telecom, unicom, mobile string) {
	routeProbeMu.Lock()
	if !routeProbeCur.at.IsZero() && time.Since(routeProbeCur.at) < routeProbeTTL {
		cur := routeProbeCur
		routeProbeMu.Unlock()
		return cur.telecom, cur.unicom, cur.mobile
	}
	routeProbeMu.Unlock()

	telecom, unicom, mobile = defaultRouteTelecom, defaultRouteUnicom, defaultRouteMobile

	short := "GlassCustom"
	if theme, err := config.GetAs[string]("theme"); err == nil && strings.TrimSpace(theme) != "" {
		short = strings.TrimSpace(theme)
	}
	db := dbcore.GetDBInstance()
	tc := models.ThemeConfiguration{}
	if err := db.Model(&models.ThemeConfiguration{}).Where("short = ?", short).First(&tc).Error; err == nil {
		var data map[string]any
		if json.Unmarshal([]byte(tc.Data), &data) == nil {
			if v := settingString(data["routeProbeTelecom"]); v != "" {
				telecom = v
			}
			if v := settingString(data["routeProbeUnicom"]); v != "" {
				unicom = v
			}
			if v := settingString(data["routeProbeMobile"]); v != "" {
				mobile = v
			}
		}
	}

	routeProbeMu.Lock()
	routeProbeCur = routeProbeSettings{at: time.Now(), telecom: telecom, unicom: unicom, mobile: mobile}
	routeProbeMu.Unlock()
	return telecom, unicom, mobile
}

func settingString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

// RouteProbeTarget 按任务名判断运营商，返回对应的线路检测 IP。
// 判断不出运营商时返回空串，探针会退回用任务目标本身做探测。
func RouteProbeTarget(taskName string) string {
	carrier := carrierFromTaskName(taskName)
	if carrier == "" {
		return ""
	}
	telecom, unicom, mobile := routeProbeIPs()
	switch carrier {
	case "电信":
		return telecom
	case "联通":
		return unicom
	case "移动":
		return mobile
	}
	return ""
}

// carrierFromTaskName 从任务名推断目的运营商（如「广东电信」「gd-cu」）。
func carrierFromTaskName(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return ""
	}
	switch {
	case strings.Contains(lower, "电信"), strings.Contains(lower, "telecom"),
		strings.Contains(lower, "chinanet"), strings.Contains(lower, "ctcc"):
		return "电信"
	case strings.Contains(lower, "联通"), strings.Contains(lower, "unicom"),
		strings.Contains(lower, "cucc"):
		return "联通"
	case strings.Contains(lower, "移动"), strings.Contains(lower, "mobile"),
		strings.Contains(lower, "cmcc"), strings.Contains(lower, "cmin"):
		return "移动"
	}
	return ""
}
