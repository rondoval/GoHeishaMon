// Package logger implements a Syslog/MQTT logger.
package logger

import (
	"io"
	"log"

	gsyslog "github.com/hashicorp/go-syslog"
	"github.com/rondoval/GoHeishaMon/mqtt"
)

// mqttLogQueueSize is the number of log lines buffered for MQTT. Excess lines are dropped.
const mqttLogQueueSize = 100

type mLogger struct {
	queue    chan []byte
	logDebug bool
	logHex   bool
}

var logger mLogger

// mqttWriter sends log messages via MQTT.
// Write never blocks: the log package holds a global mutex while writing, so a blocking
// write would stall every goroutine that logs.
type mqttWriter struct {
	queue chan []byte
}

func (w mqttWriter) Write(p []byte) (n int, err error) {
	// the log package reuses p, it must be copied before handing it over
	msg := make([]byte, len(p))
	copy(msg, p)
	select {
	case w.queue <- msg:
	default:
		// queue full (broker slow or unreachable) - drop, it's still in syslog
	}
	return len(p), nil
}

// SetLevel sets the logging level, i.e. enables/disables debug logging and datagram logging.
func SetLevel(loghex, logdebug bool) {
	logger.logDebug = logdebug
	logger.logHex = loghex
}

// LogHex logs heat pump datagrams. Controlled by logHex config option.
func LogHex(comment string, command []byte) {
	if logger.logHex {
		log.Printf("%s: %X\n", comment, command)
	}
}

// LogDebug logs debugging info. Controlled by logDebug config option.
func LogDebug(format string, v ...any) {
	if logger.logDebug {
		log.Printf(format, v...)
	}
}

// Configure sets up logging mechanism and enables syslog logging.
func Configure() {
	log.SetFlags(log.Lshortfile)
	syslog, err := gsyslog.NewLogger(gsyslog.LOG_INFO, "user", "heishamon")
	if err == nil {
		log.SetOutput(syslog)
	}
}

// RedirectLogMQTT enables MQTT logging. Does not disable syslog logging.
func RedirectLogMQTT(mclient *mqtt.MQTT) {
	logger.queue = make(chan []byte, mqttLogQueueSize)
	topic := mclient.LogTopic()
	client := *mclient

	go func() {
		for msg := range logger.queue {
			if client.IsConnected() {
				client.Publish(topic, msg, 0)
			}
		}
	}()

	log.Println("Enabling logging to MQTT")
	log.SetOutput(io.MultiWriter(mqttWriter{queue: logger.queue}, log.Writer()))
}
