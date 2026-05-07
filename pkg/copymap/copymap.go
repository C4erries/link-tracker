package copymap

// CopyMap returns an independent copy of src.
// For reference-type values, referenced data is not deep-copied.
func CopyMap[K comparable, V any](src map[K]V) map[K]V {
	if src == nil {
		return nil
	}

	dst := make(map[K]V, len(src))
	for k, v := range src {
		dst[k] = v
	}

	return dst
}
