# Browsing Media

Media Viewer provides an intuitive interface for navigating and viewing your media library.

## Gallery View

The gallery displays your media in a responsive grid layout. The number of columns adjusts based on your screen size.

### Item Types

Items in the gallery are indicated by visual cues:

| Type     | Indicator                              |
| -------- | -------------------------------------- |
| Folder   | Folder icon or folder thumbnail        |
| Image    | Image thumbnail                        |
| Video    | Image thumbnail with play icon overlay |
| Playlist | List icon                              |

### Item Information

On desktop, each item displays:

- Thumbnail or icon
- File name
- Type badge (folder, image, video, playlist)
- File size (for files) or item count (for folders)
- Tags (up to 3 visible, with +N indicator for more)

On mobile, items show a compact view with the name overlaid on the thumbnail.

Quick actions are revealed differently by input style:

- **Desktop**: hover exposes inline controls such as favorite, tag, download, and collect
- **Touch**: the gallery stays focused on tap, double-tap, and long-press; use selection mode for bulk actions and the lightbox for single-item tag or collection work

## Navigation

### Opening Items

- **Folders**: Click to enter the folder
- **Images**: Click to open in lightbox
- **Videos**: Click to open in lightbox
- **Playlists**: Click to open in playlist player

### Folder Navigation

Use these methods to navigate between folders:

- **Click folders** in the gallery to enter them
- **Click breadcrumb segments** to jump to parent folders
- **Press** ++escape++ to go to the parent folder (when no overlay is open)
- **Use browser back/forward** buttons

### Sorting

Control the display order using the sort controls:

**Sort Fields:**

- **Name**: Alphabetical order
- **Date**: By modification date
- **Size**: By file size
- **Type**: Grouped by file type

**Sort Order:**

Click the arrow icon to toggle between ascending and descending order.

### Filtering

Use the filter dropdown to show specific media types:

- **All**: Show all items
- **Images**: Show only images
- **Videos**: Show only videos
- **Playlists**: Show only playlists

## Hiding Items

Hide files and folders you don't want in the way.

- **Hide one item**: long press it and choose **Hide**.
- **Hide several**: select them and press **Hide** in the selection toolbar.
- **Hiding a folder** hides everything inside it.

Hidden items no longer appear in folders, search results, tag results, or when stepping
through the lightbox. Favorites, collections, and playlists you added them to still show
them. The setting is stored on the server, so it applies on every device.

To get items back, press the eye button (**Show hidden items**) in the toolbar. Hidden items
appear dimmed; long press one and choose **Unhide**, or select several and press
**Unhide**. The toggle turns itself off when you reload.

Hiding is for decluttering, not privacy: anyone logged in can show hidden items.

## Lightbox

The lightbox provides a full-screen viewing experience for images and videos.

### Opening the Lightbox

Click any image or video thumbnail to open it in the lightbox.

### Lightbox Controls

| Control           | Action                         |
| ----------------- | ------------------------------ |
| Left/Right arrows | Navigate to previous/next item |
| Close button (X)  | Close lightbox                 |
| Star icon         | Toggle favorite                |
| Tag icon          | Open tag manager               |
| Play icon         | Toggle video autoplay          |
| Loop icon         | Toggle video loop              |
| Layers icon       | Open collections drawer        |
| Download icon     | Download current file          |

The lightbox groups these top-left actions into a single toolbar so favorites, tags, autoplay, loop, and collections stay aligned across desktop and mobile layouts.

<div align="center">
  <img src="../../images/lightbox-video-toolbar.png" alt="Lightbox action toolbar showing star, tag, play, loop, and collections icons" width="300">
  <p><em>The top-left toolbar in the lightbox. Left to right: favorite, tag, autoplay, loop, and collections.</em></p>
</div>

!!! tip "Auto-Hide Interface"
After 3 seconds of viewing, control buttons and interface elements automatically fade away for an unobstructed view. Tap or click anywhere on the image or video to show or hide them. On desktop, moving your mouse shows controls automatically. Navigation arrows remain visible based on your settings.

    You can configure the clock to always stay visible (even when other controls fade) in Settings → Library → "Always Keep Clock Visible".

<div align="center">
  <img src="../../images/settings-tab-library.png" alt="Settings Library tab showing Clock and Default Sort Order controls" width="700">
  <p><em>The Library tab lets you configure the clock style and default gallery sort order.</em></p>
</div>

### Playback Speed

The speed button in the video controls (it shows the current speed, such as `1x`) offers 0.5x, 0.75x, 1x, 1.25x, 1.5x, 2x, 3x, 5x, and 10x. It works the same way in the lightbox and the playlist player.

- **The speed carries over.** The next video starts at the speed you were just using.
- **Each video remembers its own speed.** Returning to a video starts it at the speed it was last watched at, even if you have changed speed since.
- **Audio keeps its pitch** and stays in sync with the picture.
- **Audio is off at 3x and above.** The mute button and volume slider are disabled until you choose a slower speed, then your previous volume and mute settings return.

Speeds are stored in your browser, so they are not shared between devices.

#### Large videos at high speed

Playing at 5x needs five times as much data every second. When a video's bit rate multiplied by the speed passes 40 Mbit/s, the player switches to a lighter version that the server encodes as you watch (at most 720p, about 4 Mbit/s), keeping your place. It returns to the original at lower speeds, and always plays the original at normal speed and below. If the server cannot transcode, the original keeps playing.

A hardware encoder helps here: on a slow CPU the server may not encode as fast as you are watching.

### Navigation in Lightbox

- **Keyboard**: Use ++left++ and ++right++ arrow keys
- **Mouse**: Click the left/right edges of the screen
- **Touch**: Swipe left or right

### Closing the Lightbox

- Press ++escape++
- Click the X button
- Click outside the media

## Display Settings

Display preferences are stored per browser and persist across sessions.

Open **Settings** (⚙️ icon) and navigate to the **Library** tab.

### Clock

| Setting                       | Options           | Description                                                  |
| ----------------------------- | ----------------- | ------------------------------------------------------------ |
| **Show Clock**                | On / Off          | Display the current time in the lightbox and playlist player |
| **Time Format**               | 12-hour / 24-hour | Choose AM/PM or 24-hour format                               |
| **Always Keep Clock Visible** | On / Off          | Keep the clock visible even when other controls fade out     |

### Default Sort Order

| Setting            | Options                     | Description                              |
| ------------------ | --------------------------- | ---------------------------------------- |
| **Sort By**        | Name / Date Modified / Size | Default field used to sort gallery items |
| **Sort Direction** | Ascending / Descending      | Default sort direction for the gallery   |

The sort preference is applied when you open a folder for the first time; changing the sort in the gallery header overrides it for that session.

## Infinite Scroll

The gallery uses infinite scroll to load content as you browse. As you scroll down, additional items load automatically. A loading indicator appears while new items are being fetched.

If infinite scroll is unavailable, pagination controls appear at the bottom of the gallery.

### Resume Your Place

When you come back to a long folder, Media Viewer can offer a compact resume chip beside the scrubber so you can jump back near the same part of the gallery.

<div align="center">
  <img src="../../images/scroll-restore-prompt.png" alt="Resume previous position prompt anchored beside the gallery scrubber" width="320">
  <p><em>The resume chip stays lightweight and points back to your saved position on the scrubber.</em></p>
</div>

Tap <strong>Resume previous position</strong> to return near where you left off, or dismiss the chip to clear the saved checkpoint for that folder. The prompt is saved per folder, expires automatically after a week, and disappears as soon as you open an item in the lightbox.

## Mobile Considerations

### Touch Gestures

- **Tap**: Open item
- **Double-tap**: Toggle favorite
- **Long-press**: Enter selection mode and reveal bulk Tag, Favorite, and Collect actions
- **Swipe** (in lightbox): Navigate between items

### Landscape Mode

When viewing videos in landscape orientation, the interface adapts to maximize the viewing area. Controls appear on tap and auto-hide after a few seconds.

### Installing as PWA

For the best mobile experience, install Media Viewer as a Progressive Web App:

1. Open Media Viewer in Safari (iOS) or Chrome (Android)
2. Tap the share button (iOS) or menu button (Android)
3. Select "Add to Home Screen"
4. Launch from your home screen

The PWA provides:

- Full-screen experience without browser chrome
- Faster loading
- Offline access to cached thumbnails
