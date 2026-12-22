// Generate an original macOS icon at each native size using the login mark.
#import <Cocoa/Cocoa.h>
int main(int argc, const char **argv) {
    @autoreleasepool {
        if (argc != 2) return 1;
        NSString *root = [NSString stringWithUTF8String:argv[1]];
        for (NSNumber *size in @[@16,@32,@128,@256,@512]) {
            for (int scale = 1; scale <= 2; ++scale) {
                int width = [size intValue] * scale;
                NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL
                    pixelsWide:width pixelsHigh:width bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES
                    isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
                NSGraphicsContext *graphics = [NSGraphicsContext graphicsContextWithBitmapImageRep:rep];
                NSGraphicsContext.currentContext = graphics;
                CGContextRef c = graphics.CGContext;
                CGContextTranslateCTM(c,width*.095,width*.905);
                CGContextScaleCTM(c,width*.0081,-width*.0081);
                [[NSColor colorWithSRGBRed:.141 green:.369 blue:.91 alpha:1] setFill];
                [[NSBezierPath bezierPathWithRoundedRect:NSMakeRect(0,0,100,100) xRadius:23 yRadius:23] fill];
                CGContextSetRGBFillColor(c,1,1,1,1);
                CGContextMoveToPoint(c,24,21);
                CGContextAddArc(c,48,50,29,-M_PI_2,M_PI_2,0);
                CGContextAddLineToPoint(c,24,79);
                CGContextAddLineToPoint(c,35,65);
                CGContextAddArc(c,48,50,15,M_PI_2,-M_PI_2,1);
                CGContextAddLineToPoint(c,24,35);
                CGContextFillPath(c);
                CGContextSetRGBFillColor(c,.66,.85,1,1);
                CGPoint pts[] = {{24,44},{49,44},{37,58},{24,58}};
                CGContextAddLines(c,pts,4);
                CGContextFillPath(c);
                NSGraphicsContext.currentContext = nil;
                NSString *file = [NSString stringWithFormat:@"icon_%@x%@%@.png",size,size,scale==2?@"@2x":@""];
                NSData *bytes = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
                if (![bytes writeToFile:[root stringByAppendingPathComponent:file] atomically:YES]) return 1;
            }
        }
    }
    return 0;
}
