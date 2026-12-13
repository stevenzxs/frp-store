package dao

import (
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/stretchr/testify/require"
)

func TestSaveAndConsumeEmailCode(t *testing.T) {
	ctx, _ := newDaoTestCtx(t)
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().AutoMigrate(&models.EmailVerificationCode{}))
	query, mutation := NewQuery(ctx), NewMutation(ctx)
	now := time.Now().Truncate(time.Second)

	// 1. 冷却期内拒绝重复发送，冷却结束后可覆盖新码。
	require.NoError(t, mutation.SaveEmailCode("Alice@Example.com", "hash-1", 5*time.Minute, time.Minute, now))
	active, err := query.HasActiveEmailCode("alice@example.com", time.Minute, now.Add(30*time.Second))
	require.NoError(t, err)
	require.True(t, active)
	require.ErrorIs(t, mutation.SaveEmailCode("alice@example.com", "hash-2", 5*time.Minute, time.Minute, now.Add(30*time.Second)), ErrEmailCodeCooldown)
	require.NoError(t, mutation.SaveEmailCode("alice@example.com", "hash-2", 5*time.Minute, time.Minute, now.Add(61*time.Second)))

	// 2. 错误哈希累加次数，成功消费后立即删除，不能重放。
	require.ErrorIs(t, mutation.ConsumeEmailCode("alice@example.com", "wrong", now.Add(62*time.Second)), ErrEmailCodeInvalid)
	require.NoError(t, mutation.ConsumeEmailCode("alice@example.com", "hash-2", now.Add(63*time.Second)))
	require.ErrorIs(t, mutation.ConsumeEmailCode("alice@example.com", "hash-2", now.Add(64*time.Second)), ErrEmailCodeInvalid)

	// 3. 连续错 5 次后即使正确哈希也失效。
	require.NoError(t, mutation.SaveEmailCode("bob@example.com", "hash-b", 5*time.Minute, time.Minute, now))
	for i := 0; i < 5; i++ {
		require.ErrorIs(t, mutation.ConsumeEmailCode("bob@example.com", "bad", now.Add(time.Duration(i)*time.Second)), ErrEmailCodeInvalid)
	}
	require.ErrorIs(t, mutation.ConsumeEmailCode("bob@example.com", "hash-b", now.Add(10*time.Second)), ErrEmailCodeInvalid)

	// 4. 超过有效期后拒绝消费。
	require.NoError(t, mutation.SaveEmailCode("carol@example.com", "hash-c", 5*time.Minute, time.Minute, now))
	require.ErrorIs(t, mutation.ConsumeEmailCode("carol@example.com", "hash-c", now.Add(5*time.Minute+time.Second)), ErrEmailCodeInvalid)
}
