package logging

import (
	"os"
	"time"

	"github.com/sirupsen/logrus"
)

var Log *logrus.Logger

func init() {
	Log = logrus.New()
	Log.SetFormatter(&logrus.JSONFormatter{
		TimestampFormat: time.RFC3339,
	})
	Log.SetOutput(os.Stdout)
	Log.SetLevel(logrus.InfoLevel)
	if value := os.Getenv("LOG_LEVEL"); value != "" {
		if level, err := logrus.ParseLevel(value); err == nil {
			Log.SetLevel(level)
		} else {
			Log.Warnf("Unknown LOG_LEVEL %q, using info", value)
		}
	}
}
