package shortener

const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

const base = int64(len(alphabet))

// Encode converts a positive integer ID into a base62 string.
//
// Why this approach: every URL is assigned a unique, incrementing ID,
// and base62 of that ID is the short code (e.g. 125 -> "cb"). Because
// each ID is unique, the codes are collision-free by construction — no
// need to retry on duplicates like a random-string approach would.

func Encode(n int64) string {
	if n == 0 {
		return string(alphabet[0])
	}

	buf := make([]byte, 0, 11)
	for n > 0 {
		buf = append(buf, alphabet[n%base])
		n /= base
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}

	return string(buf)
}
