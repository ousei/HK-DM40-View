package api

import "dm40studio/internal/apiclient"

// Client lives in internal/apiclient so MCP can use it without linking Bluetooth.
type Client = apiclient.Client

func NewClient(port int) *Client { return apiclient.NewClient(port) }
