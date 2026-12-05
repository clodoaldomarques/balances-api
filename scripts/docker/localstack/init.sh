#!/bin/bash
# Provisiona os recursos AWS usados pela balances-api no LocalStack local.
# Equivale ao que o Terraform cria (SNS + SQS + subscription) e é idempotente.
set -euo pipefail

TOPIC_ARN="$(awslocal sns create-topic --name balances-sns-topic --query TopicArn --output text)"

QUEUE_URL="$(awslocal sqs create-queue --queue-name balances-sqs-queue --query QueueUrl --output text)"
QUEUE_ARN="$(awslocal sqs get-queue-attributes \
  --queue-url "$QUEUE_URL" \
  --attribute-names QueueArn \
  --query 'Attributes.QueueArn' \
  --output text)"

awslocal sns subscribe \
  --topic-arn "$TOPIC_ARN" \
  --protocol sqs \
  --notification-endpoint "$QUEUE_ARN" >/dev/null

echo "localstack-init: balances-api pronto"
