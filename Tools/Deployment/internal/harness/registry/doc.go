// Package registry discovers and constructs harness modules. It aggregates built-in harnesses
// (registered via init()), descriptor-only harnesses found under the MosaicDeploy/harnesses
// directory, and external harness executables found there, presenting them through a uniform
// Registry interface. A descriptor-only harness overrides a built-in with the same id. An external
// module overrides nothing and needs an id of its own. Modules are started only with an explicit
// opt-in; without it none is started and each is listed as unusable under its folder name.
package registry
