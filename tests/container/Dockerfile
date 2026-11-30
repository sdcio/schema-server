# Copyright 2024 Nokia
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

FROM golang:1.21.5 as builder

RUN apt-get update && apt-get install -y ca-certificates git-core

COPY go.mod go.sum /build/
WORKDIR /build
RUN --mount=type=cache,target=/root/.cache/go-build \
    go mod download
ADD . /build
RUN --mount=type=cache,target=/root/.cache/go-build \
    make build


FROM alpine
COPY --from=builder /build/bin/* /app/bin/
COPY ./tests /app/tests/
WORKDIR /app
RUN --mount=type=cache,target=/root/.cache \
    apk add py3-pip ;\
    pip3 install -r tests/robot/requirements.txt
