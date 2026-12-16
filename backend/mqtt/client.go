package mqtt

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"iotbackend/config"

	paho "github.com/eclipse/paho.mqtt.golang"
)

type Handler func(topic string, payload []byte)

type message struct {
	topic   string
	payload []byte
}

type Client struct {
	cfg      config.Config
	client   paho.Client
	handler  Handler
	incoming chan message
}

func NewClient(cfg config.Config, handler Handler) *Client {
	c := &Client{
		cfg:      cfg,
		handler:  handler,
		incoming: make(chan message, 512),
	}

	options := paho.NewClientOptions()
	options.AddBroker(cfg.MQTTURL)
	options.SetClientID(cfg.MQTTClientID)
	if strings.HasPrefix(cfg.MQTTURL, "ssl://") || strings.HasPrefix(cfg.MQTTURL, "tls://") {
		options.SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12})
	}
	if cfg.MQTTUsername != "" {
		options.SetUsername(cfg.MQTTUsername)
		options.SetPassword(cfg.MQTTPassword)
	}
	options.SetAutoReconnect(true)
	options.SetConnectRetry(true)
	options.SetConnectRetryInterval(3 * time.Second)
	options.SetKeepAlive(15 * time.Second)
	options.SetPingTimeout(5 * time.Second)
	options.SetWriteTimeout(5 * time.Second)
	options.SetCleanSession(true)
	options.SetOrderMatters(false)
	options.SetOnConnectHandler(func(client paho.Client) {
		log.Printf("mqtt connected to %s", cfg.MQTTURL)
		c.subscribeAll(client)
	})
	options.SetConnectionLostHandler(func(_ paho.Client, err error) {
		log.Printf("mqtt connection lost: %v", err)
	})

	options.SetDefaultPublishHandler(func(_ paho.Client, msg paho.Message) {
		c.enqueueMessage(msg.Topic(), msg.Payload())
	})

	c.client = paho.NewClient(options)
	return c
}

func (c *Client) Start(ctx context.Context) {
	go c.dispatchLoop(ctx)
	go c.connectLoop(ctx)
}

func (c *Client) connectLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		if !c.client.IsConnected() {
			token := c.client.Connect()
			if !token.WaitTimeout(8 * time.Second) {
				log.Printf("mqtt connect timeout to %s", c.cfg.MQTTURL)
			} else if err := token.Error(); err != nil {
				log.Printf("mqtt connect failed: %v", err)
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (c *Client) subscribeAll(client paho.Client) {
	topics := []string{
		c.cfg.MQTTTopicRoot + "/+/+/telemetry",
		c.cfg.MQTTTopicRoot + "/+/+/event",
		c.cfg.MQTTTopicRoot + "/+/+/ack",
		c.cfg.MQTTTopicRoot + "/+/+/availability",
	}
	for _, topic := range topics {
		token := client.Subscribe(topic, 1, nil)
		if !token.WaitTimeout(5 * time.Second) {
			log.Printf("mqtt subscribe timeout: %s", topic)
			continue
		}
		if err := token.Error(); err != nil {
			log.Printf("mqtt subscribe failed: %s: %v", topic, err)
		}
	}
}

func (c *Client) enqueueMessage(topic string, payload []byte) {
	msg := message{topic: topic, payload: append([]byte(nil), payload...)}
	select {
	case c.incoming <- msg:
	default:
		log.Printf("mqtt incoming queue full, dropping topic=%s", topic)
	}
}

func (c *Client) dispatchLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-c.incoming:
			c.dispatchOne(msg)
		}
	}
}

func (c *Client) dispatchOne(msg message) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("mqtt handler panic topic=%s: %v", msg.topic, recovered)
		}
	}()
	c.handler(msg.topic, msg.payload)
}

func (c *Client) Publish(ctx context.Context, topic string, payload []byte, qos byte, retained bool) error {
	if !c.client.IsConnected() {
		return errors.New("mqtt client is not connected")
	}
	token := c.client.Publish(topic, qos, retained, payload)
	if !token.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("mqtt publish timeout: %s", topic)
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("mqtt publish: %w", err)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	return nil
}

func (c *Client) IsConnected() bool {
	return c.client.IsConnected()
}

func (c *Client) Close() {
	if c.client.IsConnected() {
		c.client.Disconnect(250)
	}
}

func ParseTopic(root, topic string) (site, machine, kind string, ok bool) {
	prefix := strings.TrimSuffix(root, "/") + "/"
	if !strings.HasPrefix(topic, prefix) {
		return "", "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(topic, prefix), "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}
