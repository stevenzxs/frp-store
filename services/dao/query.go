package dao

import (
	"context"

	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Query interface {
	AdminQuery
	AgentQuery
	FRPClientQuery
	FRPServerQuery
	PlatformQuery
	FRPTrafficQuery
	CertQuery
	EmailCodeQuery
	EndpointQuery
	LinkQuery
	NetworkQuery
	RouteEventQuery
	SystemSettingQuery
	UserDomainQuery
	UserQuery
	WireGuardQuery
	WorkerQuery
}

type Mutation interface {
	AdminMutation
	AdminNodeMutation
	AgentMutation
	FRPClientMutation
	FRPServerMutation
	FRPTrafficMutation
	CertMutation
	EmailCodeMutation
	EndpointMutation
	LinkMutation
	NetworkMutation
	SystemSettingMutation
	UserDomainMutation
	UserMutation
	WireGuardMutation
	WorkerMutation
	UserGroupMutation
	FRPQuotaMutation
}

// queryImpl/mutationImpl 是具体表级实现的基础结构（持有 ctx）。
type queryImpl struct {
	ctx *app.Context
}

// db 是获取默认库 *gorm.DB 的便捷方法，供各子领域实现及测试直接使用。
func (q *queryImpl) db() *gorm.DB {
	return q.ctx.GetApp().GetDBManager().GetDefaultDB()
}

type mutationImpl struct {
	ctx *app.Context
}

// compositeQuery / compositeMutation 组合各子领域实现，对外暴露统一入口。
type compositeQuery struct {
	AdminQuery
	AgentQuery
	FRPClientQuery
	FRPServerQuery
	PlatformQuery
	FRPTrafficQuery
	CertQuery
	EmailCodeQuery
	EndpointQuery
	LinkQuery
	NetworkQuery
	RouteEventQuery
	SystemSettingQuery
	UserDomainQuery
	UserQuery
	WireGuardQuery
	WorkerQuery
}

type compositeMutation struct {
	AdminMutation
	AdminNodeMutation
	AgentMutation
	FRPClientMutation
	FRPServerMutation
	FRPTrafficMutation
	CertMutation
	EmailCodeMutation
	EndpointMutation
	LinkMutation
	NetworkMutation
	SystemSettingMutation
	UserDomainMutation
	UserMutation
	WireGuardMutation
	WorkerMutation
	UserGroupMutation
	FRPQuotaMutation
}

func NewQuery(ctx *app.Context) Query {
	base := &queryImpl{ctx: ctx}
	query := &compositeQuery{
		AdminQuery:         newAdminQuery(base),
		FRPClientQuery:     newFRPClientQuery(base),
		FRPServerQuery:     newFRPServerQuery(base),
		AgentQuery:         newAgentQuery(base),
		PlatformQuery:      &platformQuery{base},
		FRPTrafficQuery:    &frpTrafficQuery{base},
		CertQuery:          newCertQuery(base),
		EmailCodeQuery:     newEmailCodeQuery(base),
		EndpointQuery:      newEndpointQuery(base),
		LinkQuery:          newLinkQuery(base),
		NetworkQuery:       newNetworkQuery(base),
		RouteEventQuery:    newRouteEventQuery(base),
		SystemSettingQuery: &systemSettingQuery{base},
		UserDomainQuery:    newUserDomainQuery(base),
		UserQuery:          newUserQuery(base),
		WireGuardQuery:     newWireGuardQuery(base),
		WorkerQuery:        newWorkerQuery(base),
	}
	return query
}

func NewMutation(ctx *app.Context) Mutation {
	base := &mutationImpl{ctx: ctx}
	return &compositeMutation{
		AdminMutation:         newAdminMutation(base),
		AdminNodeMutation:     newAdminNodeMutation(base),
		FRPClientMutation:     newFRPClientMutation(base),
		FRPServerMutation:     newFRPServerMutation(base),
		AgentMutation:         newAgentMutation(base),
		FRPTrafficMutation:    &frpTrafficMutation{base},
		CertMutation:          newCertMutation(base),
		EmailCodeMutation:     newEmailCodeMutation(base),
		EndpointMutation:      newEndpointMutation(base),
		LinkMutation:          newLinkMutation(base),
		NetworkMutation:       newNetworkMutation(base),
		SystemSettingMutation: &systemSettingMutation{base},
		UserDomainMutation:    newUserDomainMutation(base),
		UserMutation:          newUserMutation(base),
		WireGuardMutation:     newWireGuardMutation(base),
		WorkerMutation:        newWorkerMutation(base),
		UserGroupMutation:     newUserGroupMutation(base),
		FRPQuotaMutation:      &frpQuotaMutation{base},
	}
}

var (
	_ Query    = (*compositeQuery)(nil)
	_ Mutation = (*compositeMutation)(nil)
)

// Gin 上下文会被复用，数据库操作使用原始请求上下文。
func requestDBContext(ctx *app.Context) context.Context {
	if request, ok := ctx.GetCtx().(*gin.Context); ok {
		return request.Request.Context()
	}
	return ctx.GetCtx()
}
