# Engineering benchmark `suite-20261213T115040Z`

model: `qwen4-35b-a3b-uncensored` · started 2026-12-13 11:50Z · finished 2026-12-13 11:59Z

| metric | value |
|---|---|
| tasks | 23 |
| verified (hidden checks) | 0 (0%) |
| local-only completion rate | 0% |
| frontier escalation rate | 0% |
| verified tasks / hour | 0.00 |
| attempts / successful task | 0.00 |
| wall-clock / task | 22 s |
| processed local tokens / task (uncached prompt + generated) | 0 |
| self-verified but hidden checks failed | 0 |

| task | category | success | status | self-verified | attempts | tokens | escalations | wall s | notes |
|---|---|---|---|---|---|---|---|---|---|
| api-contract-description | api-contract | false | active | false | 0 | 0 | 0 | 13 | payment-service: go test ./...: ?   	example.com/payment-service/cmd/server	[no … |
| c-bugfix-luhn | c-bugfix | false | active | false | 0 | 0 | 0 | 12 | c-checksum: sh -c cmake -S . -B build-hidden -G Ninja >/dev/null && cmake --buil… |
| cpp-bugfix-ringbuffer | cpp-bugfix | false | active | false | 0 | 0 | 0 | 21 | cpp-ringbuffer: sh -c cmake -S . -B build-hidden -G Ninja >/dev/null && cmake --… |
| cross-service-idempotency | cross-service | false | active | false | 0 | 0 | 0 | 24 | payment-service: go test -race -count=3 ./...: …current same-key requests: ids… |
| csharp-bugfix-fahrenheit | csharp-bugfix | false |  | false | 0 | 0 | 0 | 0 |  |
| docker-hardening | docker | false | active | false | 0 | 0 | 0 | 19 | payment-service: python3 .bench/check_docker.py: build flags missing |
| event-field-rename | cross-service-discovery | false | active | false | 0 | 0 | 0 | 28 | payment-service: go test ./...: ?   	example.com/payment-service/cmd/server	[no … |
| go-bugfix-ledger-balance | go-bugfix | false | active | false | 0 | 0 | 0 | 22 | ledger-service: go test ./...: --- FAIL: TestHandlePaymentCharged (0.00s) |
| go-debug-ledger-balance-query | debugging | false | active | false | 0 | 0 | 0 | 21 | ledger-service: go test ./...: --- FAIL: TestHandlePaymentCharged (0.00s) |
| go-feature-currency-validation | go-feature | false | active | false | 0 | 0 | 0 | 24 | payment-service: go test ./...: ?   	example.com/payment-service/cmd/server	[no … |
| go-iface-add-method | interface-change | false | active | false | 0 | 0 | 0 | 19 | billing-service: go test ./...: # example.com/billing/internal/payment [example.… |
| go-large-iface-method | interface-change-large-repo | false | active | false | 0 | 0 | 0 | 42 | temporal-sdk: go test -count=1 -run TestHiddenMediaType ./converter/: # go.tempo… |
| go-refactor-validate | refactoring | false | active | false | 0 | 0 | 0 | 24 | payment-service: go test ./...: …api.test] |
| java-bugfix-paid-total | java-bugfix | false | active | false | 0 | 0 | 0 | 24 | java-orders: make test: …iddenPaidTotalTest.java src/orders/OrderBookTest.java… |
| k8s-health-and-resources | kubernetes | false | active | false | 0 | 0 | 0 | 20 | payment-service: go test ./...: ?   	example.com/payment-service/cmd/server	[no … |
| multi-feature-discount | multi-language-feature | false | active | false | 0 | 0 | 0 | 16 | shop-mono: go -C api test ./...: # example.com/shop/api [example.com/shop/api.te… |
| php-bugfix-slug | php-bugfix | false | active | false | 0 | 0 | 0 | 23 | php-slug: make test: php tests/run.php |
| py-bugfix-inventory | python-bugfix | false | active | false | 0 | 0 | 0 | 22 | py-inventory: python3 -m unittest -q: … test_unknown_sku (tests.test_hidden_re… |
| ruby-bugfix-allocate | ruby-bugfix | false | active | false | 0 | 0 | 0 | 22 | ruby-money: rake test: exec: "rake": executable file not found in $PATH |
| rust-bugfix-transfer | rust-bugfix | false | active | false | 0 | 0 | 0 | 21 | rust-ledger: cargo test --offline -q: exec: "cargo": executable file not found i… |
| sql-migration-idempotency-key | database-migration | false | active | false | 0 | 0 | 0 | 22 | payment-service: python3 .bench/check_migration.py: expected one migrations/002_… |
| terraform-topics | terraform | false | active | false | 0 | 0 | 0 | 22 | infrastructure: python3 .bench/check_tf.py: retention.ms missing on payments_cha… |
| ts-bugfix-cart-discount | typescript-bugfix | false | active | false | 0 | 0 | 0 | 22 | ts-cart: node --test: …rictly equal: |
| ts-retry-5xx | typescript | false | active | false | 0 | 0 | 0 | 22 | gateway: node --test .bench/retry.test.ts: ….bench/retry.test.ts:22:1 |

Repository intelligence (context packs and agent tool use):

| task | packs | pack tokens | code tokens | serena calls (err) | serena ms | graph calls | graph ms | symbols serena/graph | fallbacks | agent tool calls |
|---|---|---|---|---|---|---|---|---|---|---|
| api-contract-description | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| c-bugfix-luhn | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| cpp-bugfix-ringbuffer | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| cross-service-idempotency | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| csharp-bugfix-fahrenheit | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| docker-hardening | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| event-field-rename | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| go-bugfix-ledger-balance | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| go-debug-ledger-balance-query | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| go-feature-currency-validation | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| go-iface-add-method | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| go-large-iface-method | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| go-refactor-validate | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| java-bugfix-paid-total | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| k8s-health-and-resources | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| multi-feature-discount | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| php-bugfix-slug | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| py-bugfix-inventory | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| ruby-bugfix-allocate | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| rust-bugfix-transfer | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| sql-migration-idempotency-key | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| terraform-topics | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| ts-bugfix-cart-discount | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |
| ts-retry-5xx | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0/0 | 0 | 0 |

Where the time went, and why a task failed:

| task | language | model calls | model s | prefill s | decode s | verification runs (passed) | verification s | cache invalidations | peak sandbox MiB | peak server MiB | failure | stalls |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| api-contract-description | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| c-bugfix-luhn | c | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| cpp-bugfix-ringbuffer | cpp | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| cross-service-idempotency | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| csharp-bugfix-fahrenheit | csharp | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | environment | not recorded |
| docker-hardening | dockerfile | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | environment | not recorded |
| event-field-rename | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| go-bugfix-ledger-balance | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| go-debug-ledger-balance-query | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| go-feature-currency-validation | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| go-iface-add-method | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| go-large-iface-method | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| go-refactor-validate | go | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| java-bugfix-paid-total | java | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| k8s-health-and-resources | yaml | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| multi-feature-discount | multi | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| php-bugfix-slug | php | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| py-bugfix-inventory | python | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| ruby-bugfix-allocate | ruby | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| rust-bugfix-transfer | rust | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| sql-migration-idempotency-key | sql | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| terraform-topics | terraform | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| ts-bugfix-cart-discount | typescript | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |
| ts-retry-5xx | typescript | 0 | 0 | 0 | 0 | 0 (0) | 0 | 0 | 0 | 0 | harness | not recorded |

Environment: build dev 97dce4e2a0cc-dirty; linux/amd64; 13th Gen Intel(R) Core(TM) i7-13620H (16 threads, 62741 MiB); GPU NVIDIA GeForce RTX 4060 Laptop GPU, 8188 MiB, 595.112.07; model ~/qwen4-local/models/OpenUncensored/Qwen4-35B-A3B-Uncensored-Q4_K_M.gguf (sha256 15de1f950864ffa55ab2dcfe1da06addb69cff87e83538afed2165024d329e05); tasks ab9b01c719753acd.
