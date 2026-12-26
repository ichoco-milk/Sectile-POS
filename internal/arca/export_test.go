package arca

import (
	"testing"
	"time"
)

func SignForTest(t *testing.T, content []byte, credentials Credentials) []byte {
	t.Helper()
	message, err := sign(content, credentials.Key, credentials.Certificate, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return message
}

func ReadAmountForTest(text string) (int64, error) {
	var value amount
	err := value.UnmarshalText([]byte(text))
	return int64(value), err
}
