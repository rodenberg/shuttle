//go:build darwin && !ios && !purego

// The native side of dragging entries out of a pane. A web view cannot give
// Finder files, so the drag is an AppKit dragging session: local entries are
// their file URLs, remote ones are file promises that Shuttle downloads where
// they are dropped. Inside the window the session refuses every drop and
// reports the pointer instead, so the page handles its own drops.

#import <Cocoa/Cocoa.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>

#include "_cgo_export.h"

// Reports at most this many pointer moves a second to the page.
static const NSTimeInterval kMoveInterval = 1.0 / 30.0;

@interface ShuttleDragSource : NSObject <NSDraggingSource, NSFilePromiseProviderDelegate>
@property (nonatomic, copy) NSString *dragID;
@property (nonatomic, weak) NSWindow *window;
@property (nonatomic, strong) NSOperationQueue *promiseQueue;
@property (nonatomic) NSTimeInterval lastMove;
// pending counts the promises being written; only touched on the main thread.
@property (nonatomic) NSInteger pending;
@end

// Sources stay alive until their session ends and their promises are kept:
// a promise provider holds its delegate weakly.
static NSMutableSet<ShuttleDragSource *> *activeSources(void) {
	static NSMutableSet *sources;
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		sources = [NSMutableSet set];
	});
	return sources;
}

// releaseWhenIdle lets a source go once no promise is being written. Finder
// asks for promises after the session ends, so it waits a while first.
static void releaseWhenIdle(ShuttleDragSource *source, NSTimeInterval delay) {
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(delay * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
		if (source.pending > 0) {
			releaseWhenIdle(source, delay);
			return;
		}
		[activeSources() removeObject:source];
	});
}

// pagePoint turns a screen point into page coordinates, origin top left.
static NSPoint pagePoint(NSWindow *window, NSPoint screenPoint, BOOL *inside) {
	NSView *content = window.contentView;
	NSPoint inWindow = [window convertPointFromScreen:screenPoint];
	NSPoint inContent = [content convertPoint:inWindow fromView:nil];
	*inside = NSPointInRect(inContent, content.bounds);
	CGFloat y = content.isFlipped ? inContent.y : content.bounds.size.height - inContent.y;
	return NSMakePoint(inContent.x, y);
}

@implementation ShuttleDragSource

- (NSDragOperation)draggingSession:(NSDraggingSession *)session
	sourceOperationMaskForDraggingContext:(NSDraggingContext)context {
	// Finder copies; nothing in Shuttle takes the drop natively.
	return context == NSDraggingContextOutsideApplication ? NSDragOperationCopy : NSDragOperationNone;
}

- (void)draggingSession:(NSDraggingSession *)session movedToPoint:(NSPoint)screenPoint {
	NSWindow *window = self.window;
	if (window == nil) {
		return;
	}
	NSTimeInterval now = [NSDate timeIntervalSinceReferenceDate];
	if (now - self.lastMove < kMoveInterval) {
		return;
	}
	self.lastMove = now;
	BOOL inside = NO;
	NSPoint point = pagePoint(window, screenPoint, &inside);
	shuttleDragMoved((char *)self.dragID.UTF8String, point.x, point.y, inside ? 1 : 0);
}

- (void)draggingSession:(NSDraggingSession *)session
		   endedAtPoint:(NSPoint)screenPoint
			  operation:(NSDragOperation)operation {
	NSWindow *window = self.window;
	BOOL inside = NO;
	NSPoint point = window ? pagePoint(window, screenPoint, &inside) : NSZeroPoint;
	// A drop releases the button; Escape and a refused drop elsewhere do not
	// count. Over the window nothing accepts, so the operation is none.
	NSEvent *event = [NSApp currentEvent];
	BOOL released = event.type == NSEventTypeLeftMouseUp;
	BOOL dropped = inside && released && operation == NSDragOperationNone;
	BOOL copy = ([NSEvent modifierFlags] & NSEventModifierFlagOption) != 0;
	shuttleDragEnded((char *)self.dragID.UTF8String, point.x, point.y, dropped ? 1 : 0,
					 operation != NSDragOperationNone ? 1 : 0, copy ? 1 : 0);
	if (operation == NSDragOperationNone) {
		[activeSources() removeObject:self];
	} else {
		releaseWhenIdle(self, 60);
	}
}

- (NSString *)filePromiseProvider:(NSFilePromiseProvider *)provider fileNameForType:(NSString *)fileType {
	return provider.userInfo[@"name"];
}

- (NSOperationQueue *)operationQueueForFilePromiseProvider:(NSFilePromiseProvider *)provider {
	return self.promiseQueue;
}

- (void)filePromiseProvider:(NSFilePromiseProvider *)provider
		  writePromiseToURL:(NSURL *)url
		  completionHandler:(void (^)(NSError *))completionHandler {
	ShuttleDragSource *source = self;
	dispatch_sync(dispatch_get_main_queue(), ^{
		source.pending++;
	});
	NSDictionary *info = provider.userInfo;
	NSString *folder = url.URLByDeletingLastPathComponent.path;
	char *failure = shuttleWritePromise((char *)self.dragID.UTF8String, (char *)[info[@"path"] UTF8String],
										(char *)folder.UTF8String, [info[@"folder"] boolValue] ? 1 : 0);
	NSError *error = nil;
	if (failure != NULL) {
		NSString *message = [NSString stringWithUTF8String:failure];
		free(failure);
		error = [NSError errorWithDomain:@"app.shuttle" code:1 userInfo:@{NSLocalizedDescriptionKey: message}];
	}
	completionHandler(error);
	dispatch_async(dispatch_get_main_queue(), ^{
		source.pending--;
	});
}

@end

// contentTypeOf names the type of an entry for its promise and its icon.
static UTType *contentTypeOf(NSString *name, BOOL folder) {
	if (folder) {
		return UTTypeFolder;
	}
	UTType *type = [UTType typeWithFilenameExtension:name.pathExtension];
	return type ?: UTTypeData;
}

// shuttleBeginDrag starts a dragging session from the mouse that is down in
// the window. It returns 0 when the button was already released.
int shuttleBeginDrag(void *windowPointer, char *dragID, int remote, int count, char **paths, char **names,
					 int *folders) {
	NSWindow *window = (__bridge NSWindow *)windowPointer;
	NSView *content = window.contentView;
	if (window == nil || content == nil || count <= 0 || ([NSEvent pressedMouseButtons] & 1) == 0) {
		return 0;
	}
	NSPoint mouse = [window mouseLocationOutsideOfEventStream];
	NSEvent *event = [NSApp currentEvent];
	if (event.window != window ||
		(event.type != NSEventTypeLeftMouseDragged && event.type != NSEventTypeLeftMouseDown)) {
		event = [NSEvent mouseEventWithType:NSEventTypeLeftMouseDragged
								   location:mouse
							  modifierFlags:[NSEvent modifierFlags]
								  timestamp:[[NSProcessInfo processInfo] systemUptime]
							   windowNumber:window.windowNumber
									context:nil
								eventNumber:0
								 clickCount:1
								   pressure:1];
	}

	ShuttleDragSource *source = [ShuttleDragSource new];
	source.dragID = [NSString stringWithUTF8String:dragID];
	source.window = window;
	source.promiseQueue = [NSOperationQueue new];
	source.promiseQueue.qualityOfService = NSQualityOfServiceUserInitiated;

	NSPoint origin = [content convertPoint:mouse fromView:nil];
	NSMutableArray<NSDraggingItem *> *items = [NSMutableArray arrayWithCapacity:count];
	for (int index = 0; index < count; index++) {
		NSString *path = [NSString stringWithUTF8String:paths[index]];
		NSString *name = [NSString stringWithUTF8String:names[index]];
		BOOL folder = folders[index] != 0;
		id<NSPasteboardWriting> writer;
		NSImage *icon;
		if (remote) {
			UTType *type = contentTypeOf(name, folder);
			NSFilePromiseProvider *provider = [[NSFilePromiseProvider alloc] initWithFileType:type.identifier
																					  delegate:source];
			provider.userInfo = @{@"path": path, @"name": name, @"folder": @(folder)};
			writer = provider;
			icon = [[NSWorkspace sharedWorkspace] iconForContentType:type];
		} else {
			writer = [NSURL fileURLWithPath:path isDirectory:folder];
			icon = [[NSWorkspace sharedWorkspace] iconForFile:path];
		}
		NSDraggingItem *item = [[NSDraggingItem alloc] initWithPasteboardWriter:writer];
		CGFloat offset = MIN(index, 4) * 4.0;
		[item setDraggingFrame:NSMakeRect(origin.x - 16 + offset, origin.y - 16 - offset, 32, 32) contents:icon];
		[items addObject:item];
	}

	[activeSources() addObject:source];
	NSDraggingSession *session = [content beginDraggingSessionWithItems:items event:event source:source];
	session.animatesToStartingPositionsOnCancelOrFail = YES;
	session.draggingFormation = NSDraggingFormationPile;
	return 1;
}
