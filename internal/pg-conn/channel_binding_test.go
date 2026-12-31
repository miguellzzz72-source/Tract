package pgconn

import "testing"

func TestWithoutChannelBinding(t *testing.T) {
	for in, want := range map[string]string{
		"postgresql://u:p@h/db?sslmode=require&channel_binding=require":    "postgresql://u:p@h/db?sslmode=require",
		"postgresql://u:p@h/db?channel_binding=require&sslmode=require":    "postgresql://u:p@h/db?sslmode=require",
		"postgresql://u:p@h/db?a=1&channel_binding=prefer&sslmode=require": "postgresql://u:p@h/db?a=1&sslmode=require",
		"postgresql://u:p@h/db?channel_binding=require":                    "postgresql://u:p@h/db",
		"host=h user=u channel_binding=require sslmode=require":            "host=h user=u sslmode=require",
		"channel_binding=require host=h":                                   "host=h",
		"postgres://u:channel_binding=x@h/db?sslmode=disable":              "postgres://u:channel_binding=x@h/db?sslmode=disable",
	} {
		if got := WithoutChannelBinding(in); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}
