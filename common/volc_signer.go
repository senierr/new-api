package common

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
	"time"
)

// VolcSignature 是火山引擎 OpenAPI（HMAC-SHA256）签名结果。
type VolcSignature struct {
	XDate         string
	ContentSHA256 string
	Authorization string
}

// SignVolcOpenAPI 按火山引擎 OpenAPI 的 HMAC-SHA256 规范签名。
// 素材接口固定使用 region=cn-beijing、service=ark，Content-Type 为 application/json。
func SignVolcOpenAPI(accessKey, secretKey, host, method, path string, query url.Values, body []byte, now time.Time) VolcSignature {
	const (
		region  = "cn-beijing"
		service = "ark"
	)
	utc := now.UTC()
	xDate := utc.Format("20060102T150405Z")
	dateStamp := utc.Format("20060102")
	contentSHA := sha256Hex(body)

	canonicalHeaders := "content-type:application/json\n" +
		"host:" + host + "\n" +
		"x-content-sha256:" + contentSHA + "\n" +
		"x-date:" + xDate + "\n"
	signedHeaders := "content-type;host;x-content-sha256;x-date"
	canonicalRequest := method + "\n" + path + "\n" + canonicalQueryString(query) + "\n" +
		canonicalHeaders + "\n" + signedHeaders + "\n" + contentSHA
	scope := dateStamp + "/" + region + "/" + service + "/request"
	stringToSign := "HMAC-SHA256\n" + xDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))

	kDate := hmacSHA256([]byte(secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	kSigning := hmacSHA256(kService, "request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	return VolcSignature{
		XDate:         xDate,
		ContentSHA256: contentSHA,
		Authorization: "HMAC-SHA256 Credential=" + accessKey + "/" + scope +
			", SignedHeaders=" + signedHeaders + ", Signature=" + signature,
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

// canonicalQueryString 按参数名排序并做 RFC3986 编码，与火山签名规范一致。
func canonicalQueryString(query url.Values) string {
	if len(query) == 0 {
		return ""
	}
	keys := make([]string, 0, len(query))
	for key := range query {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(query))
	for _, key := range keys {
		values := append([]string(nil), query[key]...)
		sort.Strings(values)
		for _, value := range values {
			parts = append(parts, rfc3986Encode(key)+"="+rfc3986Encode(value))
		}
	}
	return strings.Join(parts, "&")
}

func rfc3986Encode(value string) string {
	const hexDigits = "0123456789ABCDEF"
	var builder strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			builder.WriteByte(c)
			continue
		}
		builder.WriteByte('%')
		builder.WriteByte(hexDigits[c>>4])
		builder.WriteByte(hexDigits[c&0x0f])
	}
	return builder.String()
}
