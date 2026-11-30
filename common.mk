# Copyright The Kubernetes Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# The Go version comes from go.mod; override it on the command line if needed.
GOLANG_VERSION ?= $(shell awk '/^go /{print $$2}' $(CURDIR)/go.mod)

DRIVER_NAME := dra-driver-google-tpu
MODULE := sigs.k8s.io/$(DRIVER_NAME)

VERSION  ?=
vVERSION := v$(VERSION:v%=%)

VENDOR := google.com
