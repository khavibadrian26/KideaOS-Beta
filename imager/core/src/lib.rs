// SPDX-License-Identifier: Apache-2.0

//! Pure-Rust core logic for **Kidea Imager** (`MP-07`).
//!
//! Designed to be 100% unit-testable across Windows, macOS, and Linux without
//! requiring GUI dependencies or touching real block devices.

pub mod device_policy;
pub mod firstboot;
pub mod host;
pub mod manifest;
pub mod verify;
