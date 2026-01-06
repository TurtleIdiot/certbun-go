package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type Config struct {
	Endpoint             string `json:"endpoint"`
	ApiKey               string `json:"apiKey"`
	SecretApiKey         string `json:"secretApiKey"`
	Domain               string `json:"domain"`
	CertChainPath        string `json:"certChainPath"`
	PrivateKeyPath       string `json:"privKeyPath"`
	PublicKeyPath        string `json:"pubKeyPath"`
	NotificationEndpoint string `json:"notifyEndpoint"`
}

func (c *Config) ApiKeys() ApiKeys {
	return ApiKeys{ApiKey: c.ApiKey, SecretApiKey: c.SecretApiKey}
}

type ApiKeys struct {
	ApiKey       string `json:"apikey"`
	SecretApiKey string `json:"secretapikey"`
}

type SSLCertResponse struct {
	Status     string `json:"status"`
	CertChain  string `json:"certificatechain"`
	PrivateKey string `json:"privateKey"`
	PublicKey  string `json:"publicKey"`
}

type FileWriteStatus struct {
	CertChain  bool
	PrivateKey bool
	PublicKey  bool
}

func (s *FileWriteStatus) String() string {
	var certStr, prvKStr, pubKStr string
	if s.CertChain {
		certStr = "OK"
	} else {
		certStr = "ERR"
	}
	if s.PrivateKey {
		prvKStr = "OK"
	} else {
		prvKStr = "ERR"
	}
	if s.PublicKey {
		pubKStr = "OK"
	} else {
		pubKStr = "ERR"
	}
	return fmt.Sprintf("%s - Cert: %s, PrvK: %s, PubK: %s", time.Now().Format(time.RFC1123), certStr, prvKStr, pubKStr)
}

var conf Config

func main() {
	os.Exit(run())
}

func notifyMessage(message string) {
	if conf.NotificationEndpoint == "" {
		return
	}
	message = strings.Trim(strings.TrimSpace(message), "\n")
	message = "[CERT] " + message
	_, err := http.Post(conf.NotificationEndpoint, "text/plain", strings.NewReader(message))
	if err != nil {
		fmt.Printf("Error when sending notification request: %v\n", err)
	}
}

func printNotifyF(format string, a ...any) {
	message := fmt.Sprintf(format, a...)
	fmt.Print(message)
	notifyMessage(message)
}

func run() int {
	if len(os.Args) != 2 {
		fmt.Printf("Expected 1 argument, got %d\n", len(os.Args))
		return 1
	}

	configFile, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Printf("Unable to open config file %s: %v\n", os.Args[1], err)
		return 1
	}
	defer configFile.Close()

	configBytes, err := io.ReadAll(configFile)
	if err != nil {
		fmt.Printf("Unable to read config: %v\n", err)
		return 1
	}
	err = json.Unmarshal(configBytes, &conf)
	if err != nil {
		fmt.Printf("Unable to decode config JSON: %v\n", err)
		return 1
	}
	if conf.NotificationEndpoint == "" {
		fmt.Println("Notification endpoint is empty.")
	}

	keysBytes, err := json.Marshal(conf.ApiKeys())
	if err != nil {
		printNotifyF("Unable to marshal API keys: %v\n", err)
		return 1
	}
	res, err := http.Post(fmt.Sprintf("%s/ssl/retrieve/%s", conf.Endpoint, conf.Domain), "application/json", bytes.NewReader(keysBytes))
	if err != nil {
		printNotifyF("Error making HTTP request: %v\n", err)
		return 1
	}
	if (res.StatusCode / 100) != 2 {
		printNotifyF("HTTP status not 2xx: %s\n", res.Status)
		return 1
	}

	bodyBytes, err := io.ReadAll(res.Body)
	if err != nil {
		printNotifyF("Unable to read response body: %v\n", err)
		return 1
	}
	var certs SSLCertResponse
	err = json.Unmarshal(bodyBytes, &certs)
	if err != nil {
		printNotifyF("Unable to unmarshal reponse JSON: %v\n", err)
		return 1
	}

	if certs.Status != "SUCCESS" {
		printNotifyF("Response status NOT SUCCESS: %s\n", certs.Status)
		return 1
	}

	var status FileWriteStatus
	status.CertChain = writeFile(conf.CertChainPath, certs.CertChain)
	status.PrivateKey = writeFile(conf.PrivateKeyPath, certs.PrivateKey)
	status.PublicKey = writeFile(conf.PublicKeyPath, certs.PublicKey)

	printNotifyF("%s\n", status.String())

	if status.CertChain && status.PrivateKey && status.PublicKey {
		return 0
	} else {
		return 1
	}
}

func writeFile(path string, data string) bool {
	if path == "" {
		return true
	}
	file, err := os.Create(path)
	if err != nil {
		printNotifyF("Unable to open output file %s: %v\n", path, err)
		return false
	}
	_, err = file.WriteString(data)
	if err != nil {
		printNotifyF("Unable to write to file %s: %v\n", path, err)
		return false
	}
	file.Close()
	return true
}
