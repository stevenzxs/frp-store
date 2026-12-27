package common

import (
	"net/http"
	"strings"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type RespType = any

func OKResp[T RespType](c *gin.Context, origin *T) {
	c.Header(defs.TraceIDKey, c.GetString(defs.TraceIDKey))
	if c.ContentType() == "application/x-protobuf" {
		c.ProtoBuf(http.StatusOK, origin)
	} else {
		c.JSON(http.StatusOK, OK(defs.ReqSuccess).WithBody(origin))
	}
}

func ErrResp[T RespType](c *gin.Context, origin *T, err string) {
	c.Header(defs.TraceIDKey, c.GetString(defs.TraceIDKey))
	if c.ContentType() == "application/x-protobuf" {
		if origin == nil {
			c.ProtoBuf(http.StatusInternalServerError, &pb.CommonResponse{
				Status: &pb.Status{Code: pb.RespCode_RESP_CODE_INVALID, Message: err},
			})
			return
		}
		c.ProtoBuf(http.StatusInternalServerError, origin)
	} else {
		c.JSON(http.StatusOK, Err(err).WithBody(origin))
	}
}

func ErrUnAuthorized(c *gin.Context, err string) {
	c.Header(defs.TraceIDKey, c.GetString(defs.TraceIDKey))
	if strings.Contains(strings.ToLower(c.ContentType()), "application/x-protobuf") {
		c.ProtoBuf(http.StatusUnauthorized,
			&pb.CommonResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_UNAUTHORIZED, Message: err}})
		return
	}
	path := ""
	if c.Request != nil && c.Request.URL != nil {
		path = c.Request.URL.Path
	}
	// 管理后台与自助改密走双协议 JSON status 响应，旧接口保持历史 JSON 包裹格式以兼容既有测试。
	if strings.HasPrefix(path, "/api/v2/admin/") || path == "/api/v2/user/change-password" {
		ProtoJSON(c, http.StatusUnauthorized, &pb.CommonResponse{
			Status: &pb.Status{Code: pb.RespCode_RESP_CODE_UNAUTHORIZED, Message: err},
		})
		return
	}
	c.JSON(http.StatusOK, Err(err))
}

func HTTPStatusForRespCode(code pb.RespCode) int {
	switch code {
	case pb.RespCode_RESP_CODE_SUCCESS:
		return http.StatusOK
	case pb.RespCode_RESP_CODE_INVALID:
		return http.StatusBadRequest
	case pb.RespCode_RESP_CODE_UNAUTHORIZED:
		return http.StatusUnauthorized
	case pb.RespCode_RESP_CODE_FORBIDDEN:
		return http.StatusForbidden
	case pb.RespCode_RESP_CODE_NOT_FOUND:
		return http.StatusNotFound
	case pb.RespCode_RESP_CODE_ALREADY_EXISTS, pb.RespCode_RESP_CODE_CONFLICT, pb.RespCode_RESP_CODE_HAS_DEPENDENTS:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func ProtoJSON(c *gin.Context, status int, msg proto.Message) {
	data, err := protojson.MarshalOptions{EmitUnpopulated: true, UseProtoNames: false, UseEnumNumbers: true}.Marshal(msg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, Err(err.Error()))
		return
	}
	c.Data(status, "application/json", data)
}

func OKProtoMessage(c *gin.Context, msg proto.Message) {
	c.Header(defs.TraceIDKey, c.GetString(defs.TraceIDKey))
	if strings.Contains(strings.ToLower(c.ContentType()), "application/x-protobuf") {
		c.ProtoBuf(http.StatusOK, msg)
		return
	}
	ProtoJSON(c, http.StatusOK, msg)
}

func ErrStatusResp(c *gin.Context, err string, code pb.RespCode) {
	status := HTTPStatusForRespCode(code)
	resp := &pb.CommonResponse{Status: &pb.Status{Code: code, Message: err}}
	c.Header(defs.TraceIDKey, c.GetString(defs.TraceIDKey))
	if strings.Contains(strings.ToLower(c.ContentType()), "application/x-protobuf") {
		c.ProtoBuf(status, resp)
		return
	}
	ProtoJSON(c, status, resp)
}
