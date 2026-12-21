#pragma once
// Minimal Windows x64 ABI declarations used by the freestanding native C++ client.
// Standard Windows DLLs only; no browser, CEF, WebView2, or third-party UI library.
typedef unsigned int UINT,DWORD,COLORREF; typedef int BOOL,LONG; typedef unsigned short WORD; typedef unsigned char BYTE; typedef unsigned long long ULONG_PTR,WPARAM,UINT_PTR,SIZE_T; typedef long long LONG_PTR,LPARAM,LRESULT; typedef void* HANDLE; typedef HANDLE HWND,HINSTANCE,HICON,HCURSOR,HBRUSH,HDC,HBITMAP,HFONT,HPEN,HGDIOBJ,HMENU; typedef const wchar_t* LPCWSTR; typedef wchar_t* LPWSTR; typedef const char* LPCSTR;
#define API extern "C" __declspec(dllimport)
#define CB __stdcall
struct POINT { LONG x,y; }; struct RECT { LONG left,top,right,bottom; }; struct SIZE { LONG cx,cy; }; struct MSG { HWND hwnd; UINT message; WPARAM wParam; LPARAM lParam; DWORD time; POINT pt; DWORD lPrivate; };
struct PAINTSTRUCT { HDC hdc; BOOL fErase; RECT rcPaint; BOOL fRestore,fIncUpdate; BYTE rgbReserved[32]; };
typedef LRESULT(CB *WNDPROC)(HWND,UINT,WPARAM,LPARAM);
struct WNDCLASSEXW { UINT cbSize,style; WNDPROC lpfnWndProc; int cbClsExtra,cbWndExtra; HINSTANCE hInstance; HICON hIcon; HCURSOR hCursor; HBRUSH hbrBackground; LPCWSTR lpszMenuName,lpszClassName; HICON hIconSm; };
struct SECURITY_ATTRIBUTES { DWORD nLength; void* lpSecurityDescriptor; BOOL bInheritHandle; };
struct STARTUPINFOW { DWORD cb; LPWSTR lpReserved,lpDesktop,lpTitle; DWORD dwX,dwY,dwXSize,dwYSize,dwXCountChars,dwYCountChars,dwFillAttribute,dwFlags; WORD wShowWindow,cbReserved2; BYTE* lpReserved2; HANDLE hStdInput,hStdOutput,hStdError; };
struct PROCESS_INFORMATION { HANDLE hProcess,hThread; DWORD dwProcessId,dwThreadId; };
struct MINMAXINFO { POINT ptReserved,ptMaxSize,ptMaxPosition,ptMinTrackSize,ptMaxTrackSize; };
struct BITMAP { LONG bmType,bmWidth,bmHeight,bmWidthBytes; WORD bmPlanes,bmBitsPixel; void* bmBits; };
struct TRACKMOUSEEVENT { DWORD cbSize,dwFlags; HWND hwndTrack; DWORD dwHoverTime; };
#define RGB(r,g,b) ((COLORREF)((BYTE)(r)|((WORD)(BYTE)(g)<<8)|((DWORD)(BYTE)(b)<<16)))
#define WM_CREATE 1
#define WM_DESTROY 2
#define WM_SIZE 5
#define WM_PAINT 15
#define WM_CLOSE 16
#define WM_ERASEBKGND 20
#define WM_GETMINMAXINFO 36
#define WM_KEYDOWN 256
#define WM_COMMAND 273
#define WM_TIMER 275
#define WM_CTLCOLOREDIT 307
#define WM_MOUSEMOVE 512
#define WM_LBUTTONDOWN 513
#define WM_LBUTTONUP 514
#define WM_CANCELMODE 31
#define WM_CAPTURECHANGED 533
#define WM_MOUSELEAVE 675
#define WM_APP 0x8000
#define WS_OVERLAPPEDWINDOW 0x00CF0000
#define WS_CHILD 0x40000000
#define WS_VISIBLE 0x10000000
#define WS_TABSTOP 0x10000
#define WS_CLIPCHILDREN 0x02000000
#define ES_AUTOHSCROLL 0x80
#define WS_EX_CLIENTEDGE 0x200
#define SW_SHOW 5
#define SW_HIDE 0
#define SW_RESTORE 9
#define MB_OK 0
#define MB_ICONERROR 0x10
#define MB_YESNO 4
#define MB_ICONQUESTION 0x20
#define IDYES 6
#define SRCCOPY 0x00CC0020
#define TRANSPARENT 1
#define DT_LEFT 0
#define DT_CENTER 1
#define DT_RIGHT 2
#define DT_VCENTER 4
#define DT_WORDBREAK 16
#define DT_SINGLELINE 32
#define DT_NOPREFIX 2048
#define DT_END_ELLIPSIS 32768
#define IMAGE_BITMAP 0
#define IMAGE_ICON 1
#define LR_LOADFROMFILE 0x10
#define LR_CREATEDIBSECTION 0x2000
#define WM_SETFONT 48
#define EM_SETLIMITTEXT 197
#define MF_STRING 0
#define TPM_RETURNCMD 0x100
#define TPM_RIGHTBUTTON 2
#define VK_TAB 9
#define VK_RETURN 13
#define VK_ESCAPE 27
#define VK_SHIFT 16
#define VK_SPACE 32
API void ExitProcess(UINT); API HINSTANCE GetModuleHandleW(LPCWSTR); API DWORD GetModuleFileNameW(HINSTANCE,LPWSTR,DWORD); API UINT GetSystemDirectoryW(LPWSTR,UINT); API HANDLE CreateMutexW(SECURITY_ATTRIBUTES*,BOOL,LPCWSTR); API DWORD GetLastError(); API BOOL CloseHandle(HANDLE); API BOOL CreatePipe(HANDLE*,HANDLE*,SECURITY_ATTRIBUTES*,DWORD); API BOOL SetHandleInformation(HANDLE,DWORD,DWORD); API BOOL CreateProcessW(LPCWSTR,LPWSTR,SECURITY_ATTRIBUTES*,SECURITY_ATTRIBUTES*,BOOL,DWORD,void*,LPCWSTR,STARTUPINFOW*,PROCESS_INFORMATION*); API BOOL ReadFile(HANDLE,void*,DWORD,DWORD*,void*); API BOOL WriteFile(HANDLE,const void*,DWORD,DWORD*,void*); API HANDLE CreateThread(SECURITY_ATTRIBUTES*,SIZE_T,DWORD(CB*)(void*),void*,DWORD,DWORD*); API HANDLE GetProcessHeap(); API void* HeapAlloc(HANDLE,DWORD,SIZE_T); API BOOL HeapFree(HANDLE,DWORD,void*); API DWORD WaitForSingleObject(HANDLE,DWORD); API int MultiByteToWideChar(UINT,DWORD,LPCSTR,int,LPWSTR,int); API int WideCharToMultiByte(UINT,DWORD,LPCWSTR,int,char*,int,LPCSTR,BOOL*); API unsigned long long GetTickCount64(); API void Sleep(DWORD); API BOOL SetCurrentDirectoryW(LPCWSTR); API HANDLE GetStdHandle(DWORD);
API unsigned short RegisterClassExW(const WNDCLASSEXW*); API HWND CreateWindowExW(DWORD,LPCWSTR,LPCWSTR,DWORD,int,int,int,int,HWND,HMENU,HINSTANCE,void*); API LRESULT DefWindowProcW(HWND,UINT,WPARAM,LPARAM); API BOOL ShowWindow(HWND,int); API BOOL UpdateWindow(HWND); API BOOL GetMessageW(MSG*,HWND,UINT,UINT); API BOOL TranslateMessage(const MSG*); API LRESULT DispatchMessageW(const MSG*); API void PostQuitMessage(int); API BOOL DestroyWindow(HWND); API HDC BeginPaint(HWND,PAINTSTRUCT*); API BOOL EndPaint(HWND,const PAINTSTRUCT*); API BOOL GetClientRect(HWND,RECT*); API BOOL InvalidateRect(HWND,const RECT*,BOOL); API int FillRect(HDC,const RECT*,HBRUSH); API int DrawTextW(HDC,LPCWSTR,int,RECT*,UINT); API HANDLE LoadImageW(HINSTANCE,LPCWSTR,UINT,int,int,UINT); API HICON LoadIconW(HINSTANCE,LPCWSTR); API HCURSOR LoadCursorW(HINSTANCE,LPCWSTR); API HCURSOR SetCursor(HCURSOR); API HWND FindWindowW(LPCWSTR,LPCWSTR); API BOOL SetForegroundWindow(HWND); API BOOL PostMessageW(HWND,UINT,WPARAM,LPARAM); API UINT_PTR SetTimer(HWND,UINT_PTR,UINT,void*); API BOOL KillTimer(HWND,UINT_PTR); API int MessageBoxW(HWND,LPCWSTR,LPCWSTR,UINT); API BOOL MoveWindow(HWND,int,int,int,int,BOOL); API BOOL SetWindowTextW(HWND,LPCWSTR); API int GetWindowTextW(HWND,LPWSTR,int); API LRESULT SendMessageW(HWND,UINT,WPARAM,LPARAM); API HWND SetFocus(HWND); API BOOL EnableWindow(HWND,BOOL); API HMENU CreatePopupMenu(); API BOOL AppendMenuW(HMENU,UINT,UINT_PTR,LPCWSTR); API UINT TrackPopupMenu(HMENU,UINT,int,int,int,HWND,const RECT*); API BOOL DestroyMenu(HMENU); API BOOL ClientToScreen(HWND,POINT*); API BOOL TrackMouseEvent(TRACKMOUSEEVENT*); API short GetKeyState(int); API BOOL SetProcessDPIAware(); API BOOL IsWindowVisible(HWND); API HWND GetFocus(); API HDC GetDC(HWND); API int ReleaseDC(HWND,HDC); API BOOL SetWindowPos(HWND,HWND,int,int,int,int,UINT); API BOOL AdjustWindowRect(RECT*,DWORD,BOOL); API int GetSystemMetrics(int); API BOOL OpenClipboard(HWND); API BOOL EmptyClipboard(); API HANDLE SetClipboardData(UINT,HANDLE); API BOOL CloseClipboard(); API HANDLE GlobalAlloc(UINT,SIZE_T); API void* GlobalLock(HANDLE); API BOOL GlobalUnlock(HANDLE); API HANDLE GlobalFree(HANDLE);
API HDC CreateCompatibleDC(HDC); API HBITMAP CreateCompatibleBitmap(HDC,int,int); API HGDIOBJ SelectObject(HDC,HGDIOBJ); API BOOL DeleteObject(HGDIOBJ); API BOOL DeleteDC(HDC); API HBRUSH CreateSolidBrush(COLORREF); API HPEN CreatePen(int,int,COLORREF); API BOOL RoundRect(HDC,int,int,int,int,int,int); API BOOL Rectangle(HDC,int,int,int,int); API BOOL Ellipse(HDC,int,int,int,int); API BOOL MoveToEx(HDC,int,int,POINT*); API BOOL LineTo(HDC,int,int); API int SetBkMode(HDC,int); API COLORREF SetTextColor(HDC,COLORREF); API COLORREF SetBkColor(HDC,COLORREF); API HFONT CreateFontW(int,int,int,int,int,DWORD,DWORD,DWORD,DWORD,DWORD,DWORD,DWORD,DWORD,LPCWSTR); API BOOL BitBlt(HDC,int,int,int,int,HDC,int,int,DWORD); API BOOL StretchBlt(HDC,int,int,int,int,HDC,int,int,int,int,DWORD); API int GetObjectW(HGDIOBJ,int,void*); API int SetStretchBltMode(HDC,int); API int SaveDC(HDC); API BOOL RestoreDC(HDC,int); API int IntersectClipRect(HDC,int,int,int,int); API HGDIOBJ GetStockObject(int); API BOOL Arc(HDC,int,int,int,int,int,int,int,int);
API int sprintf(char*,const char*,...); API int strcmp(const char*,const char*); API int strncmp(const char*,const char*,SIZE_T); API SIZE_T strlen(const char*); API double strtod(const char*,char**); API int atoi(const char*); API void* memcpy(void*,const void*,SIZE_T); API void* memset(void*,int,SIZE_T); API char* strstr(const char*,const char*);
API HANDLE ShellExecuteW(HWND,LPCWSTR,LPCWSTR,LPCWSTR,LPCWSTR,int);
struct OPENFILENAMEW { DWORD lStructSize; HWND hwndOwner; HINSTANCE hInstance; LPCWSTR lpstrFilter; LPWSTR lpstrCustomFilter; DWORD nMaxCustFilter,nFilterIndex; LPWSTR lpstrFile; DWORD nMaxFile; LPWSTR lpstrFileTitle; DWORD nMaxFileTitle; LPCWSTR lpstrInitialDir,lpstrTitle; DWORD Flags; WORD nFileOffset,nFileExtension; LPCWSTR lpstrDefExt; LPARAM lCustData; void* lpfnHook; LPCWSTR lpTemplateName; void* pvReserved; DWORD dwReserved,FlagsEx; };
API BOOL GetOpenFileNameW(OPENFILENAMEW*);
API LONG DwmSetWindowAttribute(HWND,DWORD,const void*,DWORD);
struct RxIfTable2;
API DWORD GetIfTable2(RxIfTable2**);
API void FreeMibTable(void*);
struct RxNotifyIconData{DWORD cbSize;HWND hWnd;UINT id,flags,callback;HICON icon;wchar_t tip[128];DWORD state,stateMask;wchar_t info[256];UINT version;wchar_t infoTitle[64];DWORD infoFlags;BYTE guid[16];HICON balloonIcon;};
static_assert(sizeof(RxNotifyIconData)==976,"NOTIFYICONDATAW x64 ABI mismatch");
API BOOL Shell_NotifyIconW(DWORD,RxNotifyIconData*);
API UINT RegisterWindowMessageW(LPCWSTR);
API BOOL GetCursorPos(POINT*);

API BOOL ScreenToClient(HWND,POINT*);
API BOOL SystemParametersInfoW(UINT,UINT,void*,UINT);
API int GetDeviceCaps(HDC,int);

#define WM_NCHITTEST 0x84

// Self-contained executable resources and private per-launch engine staging.
API HANDLE FindResourceW(HINSTANCE,LPCWSTR,LPCWSTR);
API HANDLE LoadResource(HINSTANCE,HANDLE);
API void* LockResource(HANDLE);
API DWORD SizeofResource(HINSTANCE,HANDLE);
API LONG SHGetFolderPathW(HWND,int,HANDLE,DWORD,LPWSTR);
API UINT GetTempFileNameW(LPCWSTR,LPCWSTR,UINT,LPWSTR);
API BOOL DeleteFileW(LPCWSTR);
API BOOL CreateDirectoryW(LPCWSTR,SECURITY_ATTRIBUTES*);
API BOOL RemoveDirectoryW(LPCWSTR);
API HANDLE CreateFileW(LPCWSTR,DWORD,DWORD,SECURITY_ATTRIBUTES*,DWORD,DWORD,HANDLE);
API LPWSTR GetCommandLineW();
API BOOL PeekNamedPipe(HANDLE,void*,DWORD,DWORD*,DWORD*,DWORD*);

API BOOL GetExitCodeProcess(HANDLE,DWORD*);

API HWND SetCapture(HWND); API HWND GetCapture(); API BOOL ReleaseCapture();

// SYSTEM_POWER_STATUS: power source check only, no settings changed.
struct RxSystemPowerStatus{BYTE acLineStatus,batteryFlag,batteryLifePercent,systemStatusFlag;DWORD batteryLifeTime,batteryFullLifeTime;};
static_assert(sizeof(RxSystemPowerStatus)==12,"SYSTEM_POWER_STATUS ABI mismatch");
API BOOL GetSystemPowerStatus(RxSystemPowerStatus*);
