package app

import (
	"encoding/json"
	"strconv"
	"strings"
)

const recentRequestBucketCapacity = 20

type recentRequestBucket struct {
	Time    string `json:"time"`
	Success int64  `json:"success"`
	Failed  int64  `json:"failed"`
}

func nonNilRecentRequestBuckets(values []recentRequestBucket) []recentRequestBucket {
	if len(values) == 0 {
		return []recentRequestBucket{}
	}
	out := append([]recentRequestBucket(nil), values...)
	return trimRecentRequestBuckets(out)
}

func recentRequestBucketsFromAny(value any) []recentRequestBucket {
	out := []recentRequestBucket{}
	switch typed := value.(type) {
	case []recentRequestBucket:
		out = append(out, typed...)
	case []map[string]any:
		for _, item := range typed {
			if bucket, ok := recentRequestBucketFromMap(item); ok {
				out = append(out, bucket)
			}
		}
	case []any:
		for _, item := range typed {
			object, ok := item.(map[string]any)
			if !ok || object == nil {
				continue
			}
			if bucket, valid := recentRequestBucketFromMap(object); valid {
				out = append(out, bucket)
			}
		}
	}
	return trimRecentRequestBuckets(out)
}

func recentRequestBucketFromMap(item map[string]any) (recentRequestBucket, bool) {
	if item == nil {
		return recentRequestBucket{}, false
	}
	_, hasTime := item["time"]
	_, hasSuccess := item["success"]
	_, hasFailed := item["failed"]
	if !hasTime && !hasSuccess && !hasFailed {
		return recentRequestBucket{}, false
	}
	return recentRequestBucket{
		Time:    strings.TrimSpace(keeperString(item["time"])),
		Success: recentRequestInt64(item["success"]),
		Failed:  recentRequestInt64(item["failed"]),
	}, true
}

func recentRequestInt64(value any) int64 {
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int8:
		return int64(typed)
	case int16:
		return int64(typed)
	case int32:
		return int64(typed)
	case int64:
		return typed
	case uint:
		return int64(typed)
	case uint8:
		return int64(typed)
	case uint16:
		return int64(typed)
	case uint32:
		return int64(typed)
	case uint64:
		return int64(typed)
	case float32:
		return int64(typed)
	case float64:
		return int64(typed)
	case json.Number:
		parsed, _ := typed.Int64()
		return parsed
	case string:
		parsed, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return parsed
	default:
		return 0
	}
}

func trimRecentRequestBuckets(values []recentRequestBucket) []recentRequestBucket {
	if len(values) == 0 {
		return []recentRequestBucket{}
	}
	if len(values) > recentRequestBucketCapacity {
		values = values[len(values)-recentRequestBucketCapacity:]
	}
	return append([]recentRequestBucket(nil), values...)
}

func mergeRecentRequestBuckets(dst, src []recentRequestBucket) []recentRequestBucket {
	if len(dst) == 0 {
		return nonNilRecentRequestBuckets(src)
	}
	if len(src) == 0 {
		return nonNilRecentRequestBuckets(dst)
	}
	length := len(dst)
	if len(src) > length {
		length = len(src)
	}
	merged := make([]recentRequestBucket, length)
	for index := 0; index < length; index++ {
		if index < len(dst) {
			merged[index] = dst[index]
		}
		if index < len(src) {
			if strings.TrimSpace(merged[index].Time) == "" {
				merged[index].Time = src[index].Time
			}
			merged[index].Success += src[index].Success
			merged[index].Failed += src[index].Failed
		}
	}
	return trimRecentRequestBuckets(merged)
}
