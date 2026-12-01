// Package objcx holds the small Objective-C helpers Reel's macOS code shares, on top of purego and NSGo's apple package: loading frameworks, classes and selectors, NSString, NSURL, NSArray and NSError conversions, registering a class once, CoreGraphics and CoreMedia value types, serial dispatch queues, the system uptime clock, and the CoreGraphics calls that read the pointer and a window's bounds.
//
// Blocks come from apple.NewBlock, never purego's objc.NewBlock (see the apple package); code that sends Objective-C messages off the main thread wraps them in apple.WithAutoreleasePool. The helpers build only for darwin; on other platforms the package is empty.
package objcx
