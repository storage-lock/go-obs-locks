package obs_locks

import (
	"context"
	"fmt"

	"github.com/minio/minio-go/v7"
	obs_storage "github.com/storage-lock/go-obs-storage"
	storage_lock "github.com/storage-lock/go-storage-lock"
	storage_lock_factory "github.com/storage-lock/go-storage-lock-factory"
)

// 本文件补齐 T4 审查发现的透传缺口：obs-locks 之前只能靠包级
// SetDefaultTimeProvider 换时间源，无法按工厂实例指定 KeyPrefix / Region 或
// 显式覆盖 TimeProvider。
//
// 注意：工厂按 client 指针（或 endpoint+bucket 字符串）单例缓存，第一次初始化
// 后 storageOptions 不再生效；想换参数请先 ShutdownAllFactories 再重建。

// GetOBSLockFactoryByClientWithStorageOptions 与 GetOBSLockFactoryByClient 相同，
// 可额外指定底层 OBSStorageOptions。storageOptions 为 nil 时等价于旧入口。
//
// storageOptions 的 ConnectionManager 会被强制替换为「复用入参 client」的连接管理器，
// BucketName 为空时填 bucketName；其余字段按调用方传入的值生效。
func GetOBSLockFactoryByClientWithStorageOptions(ctx context.Context, client *minio.Client, bucketName string, storageOptions *obs_storage.OBSStorageOptions) (*storage_lock_factory.StorageLockFactory[*minio.Client], error) {
	if storageOptions == nil {
		return GetOBSLockFactoryByClient(ctx, client, bucketName)
	}
	if client == nil {
		return nil, fmt.Errorf("client can not nil")
	}
	return obsClientBeanFactory.GetOrInit(ctx, client, func(ctx context.Context) (*storage_lock_factory.StorageLockFactory[*minio.Client], error) {
		cm := obs_storage.NewOBSConnectionManagerFromClient(client)
		storageOptions.SetConnectionManager(cm)
		if storageOptions.BucketName == "" {
			storageOptions.SetBucketName(bucketName)
		}
		storage, err := newOBSStorage(ctx, storageOptions)
		if err != nil {
			return nil, err
		}
		return storage_lock_factory.NewStorageLockFactory[*minio.Client](storage, nil), nil
	})
}

// NewOBSLockByClientWithStorageOptions 从已有 OBS 客户端 + 底层 Storage 选项 + 锁选项创建锁。
func NewOBSLockByClientWithStorageOptions(ctx context.Context, client *minio.Client, bucketName string, lockId string, storageOptions *obs_storage.OBSStorageOptions, options *storage_lock.StorageLockOptions) (*storage_lock.StorageLock, error) {
	factory, err := GetOBSLockFactoryByClientWithStorageOptions(ctx, client, bucketName, storageOptions)
	if err != nil {
		return nil, err
	}
	if options == nil {
		return factory.CreateLock(lockId)
	}
	if options.LockId == "" {
		options.LockId = lockId
	}
	return factory.CreateLockWithOptions(options)
}

// GetOBSLockFactoryByEndpointWithStorageOptions 与 GetOBSLockFactoryByEndpoint 相同，
// 可额外指定底层 OBSStorageOptions。storageOptions 为 nil 时等价于旧入口。
func GetOBSLockFactoryByEndpointWithStorageOptions(ctx context.Context, config *EndpointConfig, storageOptions *obs_storage.OBSStorageOptions) (*storage_lock_factory.StorageLockFactory[*minio.Client], error) {
	if storageOptions == nil {
		return GetOBSLockFactoryByEndpoint(ctx, config)
	}
	if config == nil {
		return nil, fmt.Errorf("config can not nil")
	}
	cacheKey := config.Endpoint + "/" + config.Bucket
	return obsEndpointBeanFactory.GetOrInit(ctx, cacheKey, func(ctx context.Context) (*storage_lock_factory.StorageLockFactory[*minio.Client], error) {
		cm := obs_storage.NewOBSConnectionManagerFromEndpoint(config.Endpoint, config.AccessKey, config.SecretKey, config.UseSSL)
		if config.Region != "" {
			cm.Region = config.Region
		}
		storageOptions.SetConnectionManager(cm)
		if storageOptions.BucketName == "" {
			storageOptions.SetBucketName(config.Bucket)
		}
		storage, err := newOBSStorage(ctx, storageOptions)
		if err != nil {
			return nil, err
		}
		return storage_lock_factory.NewStorageLockFactory[*minio.Client](storage, nil), nil
	})
}

// NewOBSLockByEndpointWithStorageOptions 从端点配置 + 底层 Storage 选项 + 锁选项创建锁。
func NewOBSLockByEndpointWithStorageOptions(ctx context.Context, config *EndpointConfig, lockId string, storageOptions *obs_storage.OBSStorageOptions, options *storage_lock.StorageLockOptions) (*storage_lock.StorageLock, error) {
	factory, err := GetOBSLockFactoryByEndpointWithStorageOptions(ctx, config, storageOptions)
	if err != nil {
		return nil, err
	}
	if options == nil {
		return factory.CreateLock(lockId)
	}
	if options.LockId == "" {
		options.LockId = lockId
	}
	return factory.CreateLockWithOptions(options)
}
