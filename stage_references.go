package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var fileDirective = regexp.MustCompile(`(?im)^\s*(?:%\s*(?:geom|irc)\s+)?(%\s*moinp|inhessname|hess_filename|neb_end_xyzfile)\b([^\r\n]*)`)
var fileDirectiveValue = regexp.MustCompile(`^\s*(?:"([^"\r\n]+)"|(\S+))\s*(?:end\s*)?$`)
var stagedInputRedirect = regexp.MustCompile(`(?im)^\s*(?:%\s*(?:base|compound)\b|\$new_job\b)`)

func referenceFileExtension(ext string) bool {
	return ext == ".gbw" || ext == ".hess" || ext == ".cube"
}

// XYZ/INP remain small text inputs; orbital and Hessian files need a larger bound.
func jobFileSizeLimit(ext string) int {
	if referenceFileExtension(strings.ToLower(ext)) {
		return 32 << 20
	}
	return 4 << 20
}

func stageReferences(inp string) ([]string, error) {
	clean := orcaLineComments.ReplaceAllString(inp, "")
	if stagedInputRedirect.MatchString(clean) {
		return nil, fmt.Errorf("단계별 실행은 %%base, %%compound 또는 $new_job를 지원하지 않습니다")
	}
	var names []string
	hasMORead := false
	for _, match := range fileDirective.FindAllStringSubmatch(clean, -1) {
		kind := strings.ToLower(strings.TrimSpace(match[1]))
		value := fileDirectiveValue.FindStringSubmatch(match[2])
		if value == nil {
			return nil, fmt.Errorf("%s: 로컬 참조 파일명 한 개가 필요합니다", kind)
		}
		name := value[1] + value[2]
		ext := ".hess"
		switch {
		case strings.HasPrefix(kind, "%"):
			if hasMORead {
				return nil, fmt.Errorf("%%moinp GBW는 한 번만 지정하세요")
			}
			ext, hasMORead = ".gbw", true
		case kind == "neb_end_xyzfile":
			ext = ".xyz"
		}
		if !safeName(name) || !strings.EqualFold(filepath.Ext(name), ext) {
			return nil, fmt.Errorf("%s: 등록 가능한 %s 파일명만 사용하세요 (%s)", kind, ext, name)
		}
		names = append(names, name)
	}
	if keywordLine(inp)["moread"] && !hasMORead {
		return nil, fmt.Errorf("MORead에는 검증 가능한 %%moinp GBW가 필요합니다")
	}
	return names, nil
}

func stageStem(input string) string { return strings.TrimSuffix(input, filepath.Ext(input)) }

func stageCube(name, stem string) bool {
	return strings.HasSuffix(name, ".cube") && (strings.HasPrefix(name, stem+".") || strings.HasPrefix(name, stem+"_"))
}
