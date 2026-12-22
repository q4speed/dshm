// Launch the copied .app through macOS Launch Services, without a debugger.
#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>

int main(int argc, const char **argv) {
    @autoreleasepool {
        if (argc != 3) return 2;
        NSURL *bundle = [NSURL fileURLWithPath:[NSString stringWithUTF8String:argv[1]] isDirectory:YES];
        NSWorkspaceOpenConfiguration *options = [NSWorkspaceOpenConfiguration configuration];
        options.createsNewApplicationInstance = YES;
        options.arguments = @[[NSString stringWithFormat:@"--user-data-dir=%s",argv[2]]];
        __block NSRunningApplication *running;
        __block BOOL complete = NO;
        [NSWorkspace.sharedWorkspace openApplicationAtURL:bundle configuration:options
            completionHandler:^(NSRunningApplication *instance, NSError *error) {
                running = instance;
                if (error) NSLog(@"Launch failed: %@",error);
                complete = YES;
            }];
        NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:60];
        BOOL visible = NO;
        while (deadline.timeIntervalSinceNow > 0) {
            [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.25]];
            if (!complete) continue;
            if (!running || running.terminated || ![running.bundleIdentifier isEqual:@"local.dshm.desktop"]) return 1;
            NSArray *windows = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly,kCGNullWindowID));
            for (NSDictionary *window in windows) {
                if ([window[@"kCGWindowOwnerPID"] intValue] != running.processIdentifier) continue;
                if ([window[@"kCGWindowLayer"] intValue] != 0) continue;
                NSDictionary *bounds = window[@"kCGWindowBounds"];
                if ([bounds[@"Width"] intValue] >= 800 && [bounds[@"Height"] intValue] >= 540) visible = YES;
            }
            if (visible) break;
        }
        if (!running) return 1;
        [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:4]];
        BOOL healthy = visible && !running.terminated;
        [running terminate];
        for (int i=0; i<60 && !running.terminated; i++) {
            [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.2]];
        }
        if (!healthy || !running.terminated) return 1;
        puts("PASS macOS Launch Services opened a visible DSHM Desktop window and quit cleanly");
    }
}
