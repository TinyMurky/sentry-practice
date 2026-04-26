# flake8: noqa

import os
import os.path

from sentry.conf.server import *
from sentry.utils.types import Bool

env = os.environ.get

postgres = env("SENTRY_POSTGRES_HOST") or (env("POSTGRES_PORT_5432_TCP_ADDR") and "postgres")
if postgres:
    DATABASES = {
        "default": {
            "ENGINE": "sentry.db.postgres",
            "NAME": (env("SENTRY_DB_NAME") or env("POSTGRES_ENV_POSTGRES_USER") or "postgres"),
            "USER": (env("SENTRY_DB_USER") or env("POSTGRES_ENV_POSTGRES_USER") or "postgres"),
            "PASSWORD": (env("SENTRY_DB_PASSWORD") or env("POSTGRES_ENV_POSTGRES_PASSWORD") or ""),
            "HOST": postgres,
            "PORT": (env("SENTRY_POSTGRES_PORT") or ""),
        }
    }

SENTRY_SINGLE_ORGANIZATION = Bool(env("SENTRY_SINGLE_ORGANIZATION", True))

redis = env("SENTRY_REDIS_HOST") or (env("REDIS_PORT_6379_TCP_ADDR") and "redis")
if not redis:
    raise Exception(
        "Error: SENTRY_REDIS_HOST is undefined, did you forget to set SENTRY_REDIS_HOST?"
    )

redis_password = env("SENTRY_REDIS_PASSWORD") or ""
redis_port = env("SENTRY_REDIS_PORT") or "6379"
redis_db = env("SENTRY_REDIS_DB") or "0"

SENTRY_OPTIONS.update(
    {
        "redis.clusters": {
            "default": {
                "hosts": {
                    0: {
                        "host": redis,
                        "password": redis_password,
                        "port": redis_port,
                        "db": redis_db,
                    }
                }
            }
        }
    }
)

SENTRY_CACHE = "sentry.cache.redis.RedisCache"

rabbitmq = env("SENTRY_RABBITMQ_HOST") or (env("RABBITMQ_PORT_5672_TCP_ADDR") and "rabbitmq")
if rabbitmq:
    BROKER_URL = (
        "amqp://"
        + (env("SENTRY_RABBITMQ_USERNAME") or "guest")
        + ":"
        + (env("SENTRY_RABBITMQ_PASSWORD") or "guest")
        + "@"
        + rabbitmq
        + "/"
        + (env("SENTRY_RABBITMQ_VHOST") or "/")
    )
else:
    BROKER_URL = f"redis://{redis_password}@{redis}:{redis_port}/{redis_db}"

SENTRY_RATELIMITER = "sentry.ratelimits.redis.RedisRateLimiter"
SENTRY_BUFFER = "sentry.buffer.redis.RedisBuffer"
SENTRY_QUOTAS = "sentry.quotas.redis.RedisQuota"
SENTRY_TSDB = "sentry.tsdb.redissnuba.RedisSnubaTSDB"
SENTRY_DIGESTS = "sentry.digests.backends.redis.RedisBackend"

SENTRY_WEB_HOST = "0.0.0.0"
SENTRY_WEB_PORT = 9000
SENTRY_WEB_OPTIONS = {}

email = env("SENTRY_EMAIL_HOST") or (env("SMTP_PORT_25_TCP_ADDR") and "smtp")
if email:
    SENTRY_OPTIONS["mail.backend"] = "smtp"
    SENTRY_OPTIONS["mail.host"] = email
    SENTRY_OPTIONS["mail.password"] = env("SENTRY_EMAIL_PASSWORD") or ""
    SENTRY_OPTIONS["mail.username"] = env("SENTRY_EMAIL_USER") or ""
    SENTRY_OPTIONS["mail.port"] = int(env("SENTRY_EMAIL_PORT") or 25)
    SENTRY_OPTIONS["mail.use-tls"] = Bool(env("SENTRY_EMAIL_USE_TLS", False))
    SENTRY_OPTIONS["mail.use-ssl"] = Bool(env("SENTRY_EMAIL_USE_SSL", False))
else:
    SENTRY_OPTIONS["mail.backend"] = "dummy"

SENTRY_OPTIONS["mail.from"] = env("SENTRY_SERVER_EMAIL") or "root@localhost"

SENTRY_OPTIONS["mail.mailgun-api-key"] = env("SENTRY_MAILGUN_API_KEY") or ""

if SENTRY_OPTIONS["mail.mailgun-api-key"]:
    SENTRY_OPTIONS["mail.enable-replies"] = True
else:
    SENTRY_OPTIONS["mail.enable-replies"] = Bool(env("SENTRY_ENABLE_EMAIL_REPLIES", False))

if SENTRY_OPTIONS["mail.enable-replies"]:
    SENTRY_OPTIONS["mail.reply-hostname"] = env("SENTRY_SMTP_HOSTNAME") or ""

secret_key = env("SENTRY_SECRET_KEY")
if not secret_key:
    raise Exception(
        "Error: SENTRY_SECRET_KEY is undefined, run `generate-secret-key` and set to -e SENTRY_SECRET_KEY"
    )

SENTRY_OPTIONS["system.secret-key"] = secret_key

# ── 服務位址覆蓋 ──────────────────────────────────────────────────────────────
# Sentry 25.x 預設把所有服務位址硬編為 127.0.0.1，Docker 環境中必須手動指向容器 hostname

# Kafka：worker / web 發佈事件到 Kafka 用
_kafka_brokers = env("SENTRY_KAFKA_HOSTS") or "kafka:9092"
KAFKA_CLUSTERS["default"]["common"]["bootstrap.servers"] = _kafka_brokers

# Snuba：事件查詢層（架在 ClickHouse 上）
SENTRY_SNUBA = f"http://{env('SENTRY_SNUBA_HOST') or 'snuba-api'}:1218"

# Symbolicator：native crash 符號解析
_symbolicator = env("SENTRY_SYMBOLICATOR_URLS") or "http://symbolicator:3021"
SENTRY_SYMBOLICATOR_URLS = [_symbolicator]

# Relay 容器以 managed mode 連線，設定 True 讓 Sentry 自動核准 Relay 的 registration
SENTRY_RELAY_OPEN_REGISTRATION = True
SENTRY_USE_RELAY = True

# Eventstream：直接寫入 Kafka（不走 Snuba HTTP API）
# Snuba 的 /tests/{entity}/eventstream 端點在 25.x 不穩定；改用 KafkaEventStream
# worker 把 post-process 後的事件寫到 Kafka "events" topic，
# 再由 snuba-consumer 讀取後寫入 ClickHouse
SENTRY_EVENTSTREAM = "sentry.eventstream.kafka.KafkaEventStream"
