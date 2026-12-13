package client

import (
	"context"
	"errors"
	"fmt"

	"github.com/tidwall/gjson"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
	"github.com/ThinkInAIXYZ/go-mcp/protocol"
)

func (client *Client) receive(ctx context.Context, msg []byte) error {
	defer pkg.Recover()

	ctx = pkg.NewCancelShieldContext(ctx)

	if !gjson.GetBytes(msg, "id").Exists() {
		notify := &protocol.JSONRPCNotification{}
		if err := pkg.JSONUnmarshal(msg, &notify); err != nil {
			return err
		}
		if notify.Method == protocol.NotificationProgress { // need sync handle
			if err := client.receiveNotify(ctx, notify); err != nil {
				notify.RawParams = nil // simplified log
				client.logger.Errorf("receive notify:%+v error: %s", notify, err.Error())
				return err
			}
			return nil
		}
		go func() {
			defer pkg.Recover()

			if err := client.receiveNotify(ctx, notify); err != nil {
				notify.RawParams = nil // simplified log
				client.logger.Errorf("receive notify:%+v error: %s", notify, err.Error())
				return
			}
		}()
		return nil
	}

	// Determine if it's a request or response
	if !gjson.GetBytes(msg, "method").Exists() {
		resp := &protocol.JSONRPCResponse{}
		if err := pkg.JSONUnmarshal(msg, &resp); err != nil {
			return err
		}
		if err := client.receiveResponse(resp); err != nil {
			resp.RawResult = nil // simplified log
			client.logger.Errorf("receive response:%+v error: %s", resp, err.Error())
			return err
		}
		return nil
	}

	req := &protocol.JSONRPCRequest{}
	if err := pkg.JSONUnmarshal(msg, &req); err != nil {
		return err
	}
	if !req.IsValid() {
		return pkg.ErrRequestInvalid
	}
	go func() {
		defer pkg.Recover()

		if err := client.receiveRequest(ctx, req); err != nil {
			req.RawParams = nil // simplified log
			client.logger.Errorf("receive request:%+v error: %s", req, err.Error())
			return
		}
	}()
	return nil
}

func (client *Client) receiveRequest(ctx context.Context, request *protocol.JSONRPCRequest) error {
	var (
		result protocol.ClientResponse
		err    error
	)

	switch request.Method {
	case protocol.Ping:
		result, err = client.handleRequestWithPing()
	// case protocol.RootsList:
	// 	result, err = client.handleRequestWithListRoots(ctx, request.RawParams)
	case protocol.SamplingCreateMessage:
		result, err = client.handleRequestWithCreateMessagesSampling(ctx, request.RawParams)
	default:
		err = fmt.Errorf("%w: method=%s", pkg.ErrMethodNotSupport, request.Method)
	}

	if err != nil {
		switch {
		case errors.Is(err, pkg.ErrMethodNotSupport):
			return client.sendMsgWithError(ctx, request.ID, protocol.MethodNotFound, err.Error())
		case errors.Is(err, pkg.ErrRequestInvalid):
			return client.sendMsgWithError(ctx, request.ID, protocol.InvalidRequest, err.Error())
		case errors.Is(err, pkg.ErrJSONUnmarshal):
			return client.sendMsgWithError(ctx, request.ID, protocol.InvalidParams, err.Error())
		default:
			return client.sendMsgWithError(ctx, request.ID, protocol.InternalError, err.Error())
		}
	}
	return client.sendMsgWithResponse(ctx, request.ID, result)
}

func (client *Client) receiveNotify(ctx context.Context, notify *protocol.JSONRPCNotification) error {
	switch notify.Method {
	case protocol.NotificationToolsListChanged:
		return client.handleNotifyWithToolsListChanged(ctx, notify.RawParams)
	case protocol.NotificationPromptsListChanged:
		return client.handleNotifyWithPromptsListChanged(ctx, notify.RawParams)
	case protocol.NotificationResourcesListChanged:
		return client.handleNotifyWithResourcesListChanged(ctx, notify.RawParams)
	case protocol.NotificationResourcesUpdated:
		return client.handleNotifyWithResourcesUpdated(ctx, notify.RawParams)
	case protocol.NotificationProgress:
		return client.handleNotifyWithProgress(ctx, notify.RawParams)
	default:
		return fmt.Errorf("%w: method=%s", pkg.ErrMethodNotSupport, notify.Method)
	}
}

func (client *Client) receiveResponse(response *protocol.JSONRPCResponse) error {
	respChan, ok := client.reqID2respChan.Get(fmt.Sprint(response.ID))
	if !ok {
		return fmt.Errorf("%w: requestID=%+v", pkg.ErrLackResponseChan, response.ID)
	}

	select {
	case respChan <- response:
	default:
		return fmt.Errorf("%w: response=%+v", pkg.ErrDuplicateResponseReceived, response)
	}
	return nil
}

func (client *Client) receiveInterrupt(err error) {
	for reqID, respChan := range client.reqID2respChan.Items() {
		select {
		case respChan <- protocol.NewJSONRPCErrorResponse(reqID, protocol.ConnectionError, err.Error()):
		default:
		}
	}
}
