# Changelog

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.0.0] - 2026-12-14

### Added

- Maintain CHANGELOG during version bumps
- Add WebView shell with bundled backend and FFmpeg
- Apply viewfinder logo across web, Android, and desktop

### Changed

- Publish a signed Android APK from the release workflow

### Fixed

- Probe hardware encoders before transcoding
- Keep contact sheet scrolling inside the sheet

## [1.0.0] - 2026-12-13

### Added

- Add M3 CLI and Tauri desktop shell

### Fixed

- Locate cargo for desktop tasks

## [0.2.0] - 2026-12-13

### Added

- Implement M0 source, sheet, and playback pipeline
- Implement M1 jobs, playback fallback, and animated media
- Add drag-and-drop and file picker uploads
- Complete M2 review workflow
- Derive bump version from conventional commits

### Fixed

- Explain and dismiss scene sampling failures