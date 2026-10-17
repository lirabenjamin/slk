// slk calendar helper: prints the events in [--from, --to) from the
// macOS calendar store (every account Calendar.app syncs) as a JSON
// array for cmd/slk/calendar.go. Read-only: it never saves or removes.
//
// slk embeds this file and compiles it with swiftc on first use, into
// its cache directory. Usage:
//   slk-cal --from <RFC 3339> --to <RFC 3339> [--calendar <name>]...
// A --calendar matches a calendar's title or its account's title.
// Exit 2: calendar access denied.
import EventKit
import Foundation

var from: Date?
var to: Date?
var wanted: [String] = []
let iso = ISO8601DateFormatter()
var args = CommandLine.arguments.dropFirst().makeIterator()
while let a = args.next() {
    guard let v = args.next() else { break }
    switch a {
    case "--from": from = iso.date(from: v)
    case "--to": to = iso.date(from: v)
    case "--calendar": wanted.append(v)
    default: break
    }
}
guard let from = from, let to = to else {
    FileHandle.standardError.write("usage: slk-cal --from <RFC3339> --to <RFC3339> [--calendar name]...\n".data(using: .utf8)!)
    exit(64)
}

let store = EKEventStore()
let done = DispatchSemaphore(value: 0)
var granted = false
if #available(macOS 14.0, *) {
    store.requestFullAccessToEvents { ok, _ in granted = ok; done.signal() }
} else {
    store.requestAccess(to: .event) { ok, _ in granted = ok; done.signal() }
}
_ = done.wait(timeout: .now() + 30)
guard granted else {
    FileHandle.standardError.write("calendar access denied\n".data(using: .utf8)!)
    exit(2)
}

// Ask the accounts to sync before reading: without this, an event added
// elsewhere (e.g. Google Calendar on the web) can take many minutes to
// reach the local store. The sync is async, so wait briefly and re-read.
store.refreshSourcesIfNecessary()
Thread.sleep(forTimeInterval: 5)
store.reset()

var calendars = store.calendars(for: .event)
if !wanted.isEmpty {
    calendars = calendars.filter { wanted.contains($0.title) || wanted.contains($0.source.title) }
}
var out: [[String: Any]] = []
if !calendars.isEmpty {
    let pred = store.predicateForEvents(withStart: from, end: to, calendars: calendars)
    for e in store.events(matching: pred) where e.status != .canceled {
        let declined = e.attendees?.contains { $0.isCurrentUser && $0.participantStatus == .declined } ?? false
        if declined { continue }
        out.append([
            "title": e.title ?? "",
            "start": iso.string(from: e.startDate),
            "end": iso.string(from: e.endDate),
            "all_day": e.isAllDay,
            "declined": false,
        ])
    }
}
let data = try! JSONSerialization.data(withJSONObject: out)
FileHandle.standardOutput.write(data)
