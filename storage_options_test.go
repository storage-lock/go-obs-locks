package obs_locks

// T4 回归测试：新增的 *WithStorageOptions 入口必须真正把底层 OBSStorageOptions 透传到
// 构造过程（此前调用方只能靠包级 SetDefaultTimeProvider 换时间源，无法指定
// KeyPrefix）。

import (
	"context"
	"testing"
	"time"

	obs_storage "github.com/storage-lock/go-obs-storage"
	"github.com/storage-lock/go-storage"
	storage_lock "github.com/storage-lock/go-storage-lock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestT4_StorageOptions_ExplicitWinsOverDefault 验证显式 storageOptions 的
// TimeProvider/KeyPrefix 覆盖包级默认值并到达构造函数。
func TestT4_StorageOptions_ExplicitWinsOverDefault(t *testing.T) {
	orig := currentTimeProvider()
	defer SetDefaultTimeProvider(orig)
	ctx := context.Background()
	require.NoError(t, ShutdownAllFactories(ctx))
	t.Cleanup(func() { assert.NoError(t, ShutdownAllFactories(ctx)) })

	var gotOptions *obs_storage.OBSStorageOptions
	old := newOBSStorage
	newOBSStorage = func(ctx context.Context, options *obs_storage.OBSStorageOptions) (storage.Storage, error) {
		gotOptions = options
		return newT4MemStorage(&t4FixedProvider{value: time.Unix(1790000000, 0)}), nil
	}
	t.Cleanup(func() { newOBSStorage = old })

	explicit := &t4FixedProvider{value: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	factory, err := GetOBSLockFactoryByClientWithStorageOptions(ctx, T4Client, "t4-bucket",
		obs_storage.NewOBSStorageOptions().
			SetKeyPrefix("t4-explicit-prefix").
			SetTimeProvider(explicit))
	require.NoError(t, err)
	require.NotNil(t, factory)
	require.NotNil(t, gotOptions)
	assert.Equal(t, explicit, gotOptions.TimeProvider, "显式 TimeProvider 必须覆盖包级默认")
	assert.Equal(t, "t4-explicit-prefix", gotOptions.KeyPrefix, "KeyPrefix 必须透传")
}

// TestT4_StorageOptions_NilOptionsFallsBack 验证 storageOptions 为 nil 时等价于旧入口。
func TestT4_StorageOptions_NilOptionsFallsBack(t *testing.T) {
	ctx := context.Background()
	require.NoError(t, ShutdownAllFactories(ctx))
	t.Cleanup(func() { assert.NoError(t, ShutdownAllFactories(ctx)) })

	var gotOptions *obs_storage.OBSStorageOptions
	old := newOBSStorage
	newOBSStorage = func(ctx context.Context, options *obs_storage.OBSStorageOptions) (storage.Storage, error) {
		gotOptions = options
		return newT4MemStorage(&t4FixedProvider{value: time.Unix(1790000000, 0)}), nil
	}
	t.Cleanup(func() { newOBSStorage = old })

	factory, err := GetOBSLockFactoryByClientWithStorageOptions(ctx, T4Client, "t4-bucket", nil)
	require.NoError(t, err)
	require.NotNil(t, factory)
	require.NotNil(t, gotOptions)
	assert.Equal(t, currentTimeProvider(), gotOptions.TimeProvider, "nil 时沿用包级默认时间源")
}

// TestT4_StorageOptions_NilInputsRejected 验证新增入口对 nil 句柄返回错误（旧实现在初始化阶段 panic）。
func TestT4_StorageOptions_NilInputsRejected(t *testing.T) {
	ctx := context.Background()
	_, err := GetOBSLockFactoryByClientWithStorageOptions(ctx, nil, "t4-bucket", obs_storage.NewOBSStorageOptions())
	assert.Error(t, err)

	_, err = NewOBSLockByClientWithStorageOptions(ctx, nil, "t4-bucket", "lock", obs_storage.NewOBSStorageOptions(), nil)
	assert.Error(t, err)

	_, err = GetOBSLockFactoryByEndpointWithStorageOptions(ctx, nil, obs_storage.NewOBSStorageOptions())
	assert.Error(t, err, "endpoint 入口必须拒绝 nil config（旧实现直接解引用 panic）")

	_, err = NewOBSLockByEndpointWithStorageOptions(ctx, nil, "lock", obs_storage.NewOBSStorageOptions(), nil)
	assert.Error(t, err)
}

// TestT4_StorageOptions_LockUsesExplicitTime 端到端：锁的时间来自显式 options 的 TimeProvider。
func TestT4_StorageOptions_LockUsesExplicitTime(t *testing.T) {
	ctx := context.Background()
	require.NoError(t, ShutdownAllFactories(ctx))
	t.Cleanup(func() { assert.NoError(t, ShutdownAllFactories(ctx)) })

	explicit := &t4FixedProvider{value: time.Date(2026, 12, 25, 13, 0, 0, 0, time.UTC)}
	old := newOBSStorage
	newOBSStorage = func(ctx context.Context, options *obs_storage.OBSStorageOptions) (storage.Storage, error) {
		return newT4MemStorage(options.TimeProvider), nil
	}
	t.Cleanup(func() { newOBSStorage = old })

	factory, err := GetOBSLockFactoryByClientWithStorageOptions(ctx, T4Client, "t4-bucket",
		obs_storage.NewOBSStorageOptions().SetTimeProvider(explicit))
	require.NoError(t, err)

	cl, err := factory.CreateLockWithOptions(storage_lock.NewStorageLockOptionsWithLockId("t4-explicit-time-lock"))
	require.NoError(t, err)
	require.NoError(t, cl.Lock(ctx, "t4-owner"))
	defer func() { assert.NoError(t, cl.UnLock(ctx, "t4-owner")) }()

	info, err := factory.Storage.Get(ctx, "t4-explicit-time-lock")
	require.NoError(t, err)
	parsed, err := storage.LockInformationFromJsonString(info)
	require.NoError(t, err)
	assert.Equal(t, explicit.value, parsed.LockBeginTime.UTC(), "锁的开始时间必须来自显式注入的时间源")
}
