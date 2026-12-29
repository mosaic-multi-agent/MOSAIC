package pricing

// pricingTemplate is the documentation written at the head of a pricing file that
// LogAnalyzer creates because it was absent. It consists only of comment and blank
// lines, so a file holding just the template loads as an empty table. Later writes
// keep it because they preserve the file's leading comment block.
const pricingTemplate = `# MosaicLogAnalyzer pricing configuration
#
# Requests are priced by (provider, model). The provider is the one recorded on
# the usage record; provider IDs follow models.dev, for example anthropic,
# github-copilot, amazon-bedrock, google-vertex-anthropic.
#
#   providers:
#     <provider-id>:
#       models:
#         <model-id>: ...   prices requests that carry that provider
#   models:
#     <model-id>: ...       prices only requests that carry no provider
#
# Lookup is strict: there is no fallback between the two sections. A request with
# a provider is priced only from that provider's models; a request without a
# provider only from the top-level models. A request that matches nothing is
# unpriced. The same model ID may appear under several providers with different
# rates.
#
# Each model entry (in either section) has a standard rate set with these five
# rates (a provider with its own cache-write durations replaces the two
# cache-write rates, see below):
#
#   input           regular input tokens
#   cache_read      tokens read from the prompt cache
#   cache_write_5m  tokens written to the 5-minute cache tier
#   cache_write_1h  tokens written to the 1-hour cache tier
#   output          output tokens
#
# All rates are amounts per million tokens (1,000,000 tokens) in the file's
# currency. Write each rate as a quoted string, for example "3.00", so YAML does
# not parse it as a float.
#
# An optional top-level "currency" key states the currency of every rate in the
# file. Allowed values are USD and EUR; there is no conversion. Without the key
# the rates are read in the effective currency (the project file's currency, else
# the global file's, else USD). If the global and project files state different
# currencies, the global entries are ignored. Example:
#
#   currency: EUR
#
# A model may also have one optional "long_context" block: a "threshold" (tokens
# per request) plus its own full rate set of the same form. A model has at most
# one long-context tier.
#
# When a usage record has no cache-write tier split, the cache write is assumed to
# use the tier set for its harness in analysis.yaml (default_cache_write_tier).
# Without that setting it uses the 5-minute tier (cache_write_5m). This applies to
# entries with cache_write_5m and cache_write_1h only.
#
# Providers with their own cache-write durations
#
# A provider needs its own durations when it bills cache writes for durations
# other than 5 minutes and 1 hour, for example OpenAI with 30 minutes and 12
# hours. Its section then states:
#
#   cache_write_durations         the durations it bills, each a whole number
#                                 followed by s, m, h or d
#   assumed_cache_write_duration  one of them; it prices cache writes logged
#                                 without a duration
#
# and each of its entries states cache_write_rates, one rate per duration, instead
# of cache_write_5m and cache_write_1h (in the long_context block too). An entry
# cannot use both forms. default_cache_write_tier does not apply to these entries.
# Cache writes of a duration without a rate, and writes logged without a duration
# when no assumed duration is stated, stay unpriced and the cost is marked partial.
#
# Example provider with its own cache-write durations:
#
#   providers:
#     openai:
#       cache_write_durations: ["30m", "12h"]
#       assumed_cache_write_duration: "30m"
#       models:
#         example-model:
#           input: "2.00"
#           cache_read: "0.10"
#           cache_write_rates: { 30m: "2.50", 12h: "5.00" }
#           output: "10.00"
#           long_context:
#             threshold: 200000
#             input: "4.00"
#             cache_read: "0.20"
#             cache_write_rates: { 30m: "5.00", 12h: "10.00" }
#             output: "15.00"
#
# Example provider entry without a long-context tier:
#
#   providers:
#     anthropic:
#       models:
#         example-model:
#           input: "3.00"
#           cache_read: "0.30"
#           cache_write_5m: "3.75"
#           cache_write_1h: "6.00"
#           output: "15.00"
#
# Example provider entry with a long-context tier:
#
#   providers:
#     github-copilot:
#       models:
#         example-long-context-model:
#           input: "3.00"
#           cache_read: "0.30"
#           cache_write_5m: "3.75"
#           cache_write_1h: "6.00"
#           output: "15.00"
#           long_context:
#             threshold: 200000
#             input: "6.00"
#             cache_read: "0.60"
#             cache_write_5m: "7.50"
#             cache_write_1h: "12.00"
#             output: "22.50"
#
# Example top-level entry for records without a provider:
#
#   models:
#     example-model:
#       input: "3.00"
#       cache_read: "0.30"
#       cache_write_5m: "3.75"
#       cache_write_1h: "6.00"
#       output: "15.00"

`
