package domain

import "io"

func readFull(r interface{ Read([]byte) (int, error) }, b []byte) (int, error) {
	return io.ReadFull(r, b)
}
