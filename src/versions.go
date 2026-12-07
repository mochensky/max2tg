package src

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxWebURL           = "https://web.max.ru/"
	yandexDownloadURL   = "https://browser.yandex.ru/download/?os=win&x64=1&full=1"
	chromeVersionsURL   = "https://versionhistory.googleapis.com/v1/chrome/platforms/win/channels/stable/versions?pageSize=1"
	versionCheckTimeout = 15 * time.Second
	maxScannedScripts   = 60
	yandexChromiumLag   = 1
)

var (
	appEntryPattern      = regexp.MustCompile(`_app/immutable/entry/app\.[\w-]+\.js`)
	rootNodePattern      = regexp.MustCompile(`nodes/0\.[\w-]+\.js`)
	maxAppVersionPattern = regexp.MustCompile("`wss://[\\w.-]+/websocket`,[\\w$]+=`(\\d+(?:\\.\\d+){1,3})`")
	scriptImportPattern  = regexp.MustCompile(`"(\.{1,2}/[\w./-]+\.js)"`)
	yandexVersionPattern = regexp.MustCompile(`/browser/yandex/(\d+)_(\d+)_(\d+)_(\d+)`)
	chromeMajorPattern   = regexp.MustCompile(`Chrome/\d+\.0\.0\.0`)
	yandexUAPattern      = regexp.MustCompile(`YaBrowser/[\d.]+`)
	chromiumBrandPattern = regexp.MustCompile(`"Chromium";v="\d+"`)
	greaseBrandPattern   = regexp.MustCompile(`"Not[^"]*Brand";v="\d+"`)
	yandexBrandPattern   = regexp.MustCompile(`"YaBrowser";v="[\d.]+"`)
	greaseCharacters     = []string{" ", "(", ":", "-", ".", "/", ")", ";", "=", "?", "_"}
	greaseBrandVersions  = []string{"8", "99", "24"}
)

func UpdateClientVersions(cfg *Config) {
	ua := cfg.UserAgent
	if ua == nil || !ua.AutoUpdateEnabled() {
		return
	}
	log := cfg.Logger("app")

	client, err := BuildHTTPClientWithProxy(GetMaxProxy(cfg), versionCheckTimeout)
	if err != nil {
		log.Warnf("Failed to configure proxy for version check: %v", err)
		client = &http.Client{Timeout: versionCheckTimeout}
	}
	checker := versionChecker{client: client, userAgent: ua.UserAgent}

	if version, err := checker.fetchMaxAppVersion(); err != nil {
		log.Warnf("Failed to get the current MAX version, using %s from config: %v", ua.AppVersion, err)
	} else if version != ua.AppVersion {
		log.Infof("MAX version updated: %s -> %s", ua.AppVersion, version)
		ua.AppVersion = version
	}

	if !yandexUAPattern.MatchString(ua.UserAgent) {
		return
	}

	yandexVersion, err := checker.fetchYandexVersion()
	if err != nil {
		log.Warnf("Failed to get the current Yandex Browser version: %v", err)
		return
	}
	chromeMajor, err := checker.fetchChromeMajor()
	if err != nil {
		log.Warnf("Failed to get the current Chromium version: %v", err)
		return
	}
	chromeMajor -= yandexChromiumLag

	userAgent := yandexUAPattern.ReplaceAllString(ua.UserAgent, "YaBrowser/"+yandexVersion)
	userAgent = chromeMajorPattern.ReplaceAllString(userAgent, fmt.Sprintf("Chrome/%d.0.0.0", chromeMajor))
	if userAgent == ua.UserAgent {
		return
	}

	log.Infof("Yandex Browser version updated: %s -> %s", ua.UserAgent, userAgent)
	ua.UserAgent = userAgent
	ua.DeviceName = deviceNameFromUserAgent(userAgent)
	if ua.SecChUA != "" {
		parts := strings.Split(yandexVersion, ".")
		secChUA := chromiumBrandPattern.ReplaceAllString(ua.SecChUA, fmt.Sprintf(`"Chromium";v="%d"`, chromeMajor))
		secChUA = greaseBrandPattern.ReplaceAllString(secChUA, greaseBrand(chromeMajor))
		secChUA = yandexBrandPattern.ReplaceAllString(secChUA, fmt.Sprintf(`"YaBrowser";v="%s.%s"`, parts[0], parts[1]))
		ua.SecChUA = secChUA
	}
}

func (ua *UserAgentConfig) AutoUpdateEnabled() bool {
	return ua.AutoUpdate == nil || *ua.AutoUpdate
}

func greaseBrand(major int) string {
	return fmt.Sprintf(`"Not%sA%sBrand";v="%s"`,
		greaseCharacters[major%len(greaseCharacters)],
		greaseCharacters[(major+1)%len(greaseCharacters)],
		greaseBrandVersions[major%len(greaseBrandVersions)])
}

type versionChecker struct {
	client    *http.Client
	userAgent string
}

func (v versionChecker) fetchText(url string, follow bool) (*http.Response, string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", v.userAgent)

	client := v.client
	if !follow {
		noRedirect := *client
		noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		client = &noRedirect
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if follow && resp.StatusCode != http.StatusOK {
		return resp, "", fmt.Errorf("%s returned HTTP %d", url, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp, "", err
	}
	return resp, string(body), nil
}

func (v versionChecker) fetchMaxAppVersion() (string, error) {
	_, page, err := v.fetchText(maxWebURL, true)
	if err != nil {
		return "", err
	}
	entry := appEntryPattern.FindString(page)
	if entry == "" {
		return "", fmt.Errorf("application entry not found")
	}

	_, app, err := v.fetchText(maxWebURL+entry, true)
	if err != nil {
		return "", err
	}
	node := rootNodePattern.FindString(app)
	if node == "" {
		return "", fmt.Errorf("root node not found")
	}

	return v.findMaxAppVersion(maxWebURL + "_app/immutable/" + node)
}

func (v versionChecker) findMaxAppVersion(rootURL string) (string, error) {
	queue := []string{rootURL}
	visited := map[string]struct{}{rootURL: {}}

	for scanned := 0; len(queue) > 0 && scanned < maxScannedScripts; scanned++ {
		scriptURL := queue[0]
		queue = queue[1:]

		_, script, err := v.fetchText(scriptURL, true)
		if err != nil {
			return "", err
		}
		if match := maxAppVersionPattern.FindStringSubmatch(script); match != nil {
			return match[1], nil
		}

		base, err := url.Parse(scriptURL)
		if err != nil {
			continue
		}
		for _, match := range scriptImportPattern.FindAllStringSubmatch(script, -1) {
			ref, err := url.Parse(match[1])
			if err != nil {
				continue
			}
			next := base.ResolveReference(ref).String()
			if _, ok := visited[next]; ok {
				continue
			}
			visited[next] = struct{}{}
			queue = append(queue, next)
		}
	}
	return "", fmt.Errorf("version not found")
}

func (v versionChecker) fetchYandexVersion() (string, error) {
	resp, _, err := v.fetchText(yandexDownloadURL, false)
	if err != nil {
		return "", err
	}
	match := yandexVersionPattern.FindStringSubmatch(resp.Header.Get("Location"))
	if match == nil {
		return "", fmt.Errorf("version not found in download link")
	}
	return strings.Join(match[1:], "."), nil
}

func (v versionChecker) fetchChromeMajor() (int, error) {
	_, body, err := v.fetchText(chromeVersionsURL, true)
	if err != nil {
		return 0, err
	}
	var result struct {
		Versions []struct {
			Version string `json:"version"`
		} `json:"versions"`
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		return 0, err
	}
	if len(result.Versions) == 0 {
		return 0, fmt.Errorf("no versions in response")
	}
	major, err := strconv.Atoi(strings.SplitN(result.Versions[0].Version, ".", 2)[0])
	if err != nil {
		return 0, err
	}
	return major, nil
}
