; The installer of the app for Windows, see deploy/build.sh. It installs for one person, so it needs no admin rights,
; and the app can update itself later. /S installs without a window, /D=C:\Folder into another folder.
;
;   makensis -DVERSION=1.0.0 -DPROGRAM=app.exe -DOUT=setup.exe deploy/windows/installer.nsi

Unicode true
ManifestDPIAware true
ManifestSupportedOS all
XPStyle on
SetCompressor /SOLID lzma
RequestExecutionLevel user

!include nsDialogs.nsh
!include LogicLib.nsh
!include WinMessages.nsh

!define NAME "BeamServ-UI"
!define PUBLISHER "MXS"
!define SITE "https://github.com/therealmaxo/BeamServ-UI"
!define ENTRY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${NAME}"

; Colours of the app
!define BG 070708
!define FIELD 19191D
!define INK F4F1EE
!define DIM 918D93
!define ACCENT FF1F2D

Name "${NAME}"
Caption "${NAME}"
UninstallCaption "${NAME}"
BrandingText " "
OutFile "${OUT}"
Icon icon.ico
UninstallIcon icon.ico
InstallDir "$LOCALAPPDATA\Programs\${NAME}"
InstallDirRegKey HKCU "${ENTRY}" InstallLocation
AutoCloseWindow true
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${VERSION}.0"
VIFileVersion "${VERSION}.0"
!macro Info KEY VALUE
	VIAddVersionKey /LANG=0 "${KEY}" "${VALUE}"
!macroend
!insertmacro Info ProductName "${NAME}"
!insertmacro Info CompanyName "${PUBLISHER}"
!insertmacro Info FileDescription "${NAME} Setup"
!insertmacro Info FileVersion "${VERSION}"
!insertmacro Info ProductVersion "${VERSION}"
!insertmacro Info LegalCopyright "${PUBLISHER}, GPL-3.0"

Page custom choose
Page instfiles "" progress
Page custom ready
UninstPage custom un.choose
UninstPage instfiles "" un.progress

!include texts.nsh

Var Scale ; dots per inch, 96 is normal
Var Big
Var Normal
Var Bold
Var Path
Var Tick
Var WithLink ; 1: with a shortcut
Var Everything ; 1: the uninstaller deletes the servers too

; ---------------------------------------------------------------- Drawing

; Turns a size for a normal screen into one for this screen
!macro Px OUT SIZE
	IntOp ${OUT} ${SIZE} * $Scale
	IntOp ${OUT} ${OUT} / 96
!macroend

; A text. STYLE: 1 centred, 2 right, 0x200 centred vertically, 0x8000 shortens a path. The handle comes in $0.
!macro Text X Y W H STYLE FONT COLOUR GROUND TEXT
	!insertmacro Px $1 ${X}
	!insertmacro Px $2 ${Y}
	!insertmacro Px $3 ${W}
	!insertmacro Px $4 ${H}
	nsDialogs::CreateControl STATIC ${WS_VISIBLE}|${WS_CHILD}|${SS_NOTIFY}|0x80|${STYLE} 0 $1 $2 $3 $4 "${TEXT}"
	Pop $0
	SendMessage $0 ${WM_SETFONT} ${FONT} 1
	SetCtlColors $0 ${COLOUR} ${GROUND}
!macroend

; Rounds the corners of $0, which has the size $3 x $4
!macro Round RADIUS
	!insertmacro Px $5 ${RADIUS}
	IntOp $6 $3 + 1
	IntOp $7 $4 + 1
	System::Call 'gdi32::CreateRoundRectRgn(i 0, i 0, i r6, i r7, i r5, i r5) p .r8'
	System::Call 'user32::SetWindowRgn(p r0, p r8, i 1)'
!macroend

!macro Button Y TEXT ACTION
	!insertmacro Text 40 ${Y} 380 46 0x201 $Bold FFFFFF ${ACCENT} "${TEXT}"
	!insertmacro Round 28
	${NSD_OnClick} $0 ${ACTION}
!macroend

; A box to tick, together with its text. The box comes in $Tick.
!macro Checkbox Y TEXT ACTION
	!insertmacro Text 40 ${Y} 20 20 0x201 $Bold FFFFFF ${FIELD} ""
	!insertmacro Round 10
	StrCpy $Tick $0
	${NSD_OnClick} $0 ${ACTION}
	!insertmacro Text 70 ${Y} 350 20 0x200 $Normal ${INK} ${BG} "${TEXT}"
	${NSD_OnClick} $0 ${ACTION}
!macroend

!macro ShowTick ON
	${If} ${ON} = 1
		SetCtlColors $Tick FFFFFF ${ACCENT}
		SendMessage $Tick ${WM_SETTEXT} 0 "STR:${U+2713}"
	${Else}
		SetCtlColors $Tick FFFFFF ${FIELD}
		SendMessage $Tick ${WM_SETTEXT} 0 "STR:"
	${EndIf}
	System::Call 'user32::InvalidateRect(p $Tick, p 0, i 1)'
!macroend

!macro Icon PARENT
	!insertmacro Px $1 194
	!insertmacro Px $2 36
	!insertmacro Px $3 72
	System::Call 'user32::LoadImage(p 0, t "$PLUGINSDIR\icon.ico", i 1, i r3, i r3, i 0x10) p .r4'
	System::Call 'user32::CreateWindowEx(i 0, t "STATIC", t "", i 0x50000203, i r1, i r2, i r3, i r3, p ${PARENT}, p 0, p 0, p 0) p .r0'
	SetCtlColors $0 ${INK} ${BG}
	SendMessage $0 0x172 1 $4 ; STM_SETIMAGE
!macroend

; A centred line on a page that was not made with nsDialogs
!macro Line PARENT Y H FONT COLOUR TEXT
	!insertmacro Px $1 20
	!insertmacro Px $2 ${Y}
	!insertmacro Px $3 420
	!insertmacro Px $4 ${H}
	System::Call 'user32::CreateWindowEx(i 0, t "STATIC", t "${TEXT}", i 0x50000081, i r1, i r2, i r3, i r4, p ${PARENT}, p 0, p 0, p 0) p .r0'
	SendMessage $0 ${WM_SETFONT} ${FONT} 1
	SetCtlColors $0 ${COLOUR} ${BG}
!macroend

; A page with the symbol and two lines
!macro Page TITLE BELOW
	nsDialogs::Create 1018
	Pop $9
	SetCtlColors $9 ${INK} ${BG}
	!insertmacro Icon $9
	!insertmacro Text 20 122 420 36 1 $Big ${INK} ${BG} "${TITLE}"
	!insertmacro Text 20 160 420 22 1 $Normal ${DIM} ${BG} "${BELOW}"
!macroend

; The window in black, without the usual buttons
!macro Window
	InitPluginsDir
	File /oname=$PLUGINSDIR\icon.ico icon.ico
	StrCpy $Scale 96
	System::Call 'user32::GetDpiForSystem() i .r0'
	${If} $0 > 96
		StrCpy $Scale $0
	${EndIf}
	CreateFont $Big "Segoe UI" 18 700
	CreateFont $Normal "Segoe UI" 10 400
	CreateFont $Bold "Segoe UI" 11 600

	SetCtlColors $HWNDPARENT ${INK} ${BG}
	System::Call 'dwmapi::DwmSetWindowAttribute(p $HWNDPARENT, i 20, *i 1, i 4)'
	!insertmacro Px $1 460
	!insertmacro Px $2 390
	System::Call '*(i 0, i 0, i r1, i r2) p .r3'
	System::Call 'user32::GetWindowLong(p $HWNDPARENT, i -16) i .r4'
	System::Call 'user32::AdjustWindowRect(p r3, i r4, i 0)'
	System::Call '*$3(i .r5, i .r6, i .r7, i .r8)'
	System::Free $3
	IntOp $7 $7 - $5
	IntOp $8 $8 - $6
	System::Call 'user32::GetSystemMetrics(i 0) i .r5'
	System::Call 'user32::GetSystemMetrics(i 1) i .r6'
	IntOp $5 $5 - $7
	IntOp $5 $5 / 2
	IntOp $6 $6 - $8
	IntOp $6 $6 / 2
	System::Call 'user32::MoveWindow(p $HWNDPARENT, i r5, i r6, i r7, i r8, i 0)'
	GetDlgItem $0 $HWNDPARENT 1018 ; where the pages go
	System::Call 'user32::MoveWindow(p r0, i 0, i 0, i r1, i r2, i 0)'
	System::Call 'user32::GetWindow(p $HWNDPARENT, i 5) p .r0' ; the buttons and lines around it
	${DoWhile} $0 <> 0
		ShowWindow $0 ${SW_HIDE}
		System::Call 'user32::GetWindow(p r0, i 2) p .r0'
	${Loop}
!macroend

!macro Hide ID
	GetDlgItem $0 $HWNDPARENT ${ID}
	ShowWindow $0 ${SW_HIDE}
!macroend

; The page shown meanwhile belongs to NSIS. It takes a second or two, so there is nothing but a line of text.
!macro Progress
	!insertmacro Hide 1
	!insertmacro Hide 2
	!insertmacro Hide 3
	FindWindow $9 "#32770" "" $HWNDPARENT
	SetCtlColors $9 ${INK} ${BG}
	System::Call 'user32::GetWindow(p r9, i 5) p .r0'
	${DoWhile} $0 <> 0
		ShowWindow $0 ${SW_HIDE}
		System::Call 'user32::GetWindow(p r0, i 2) p .r0'
	${Loop}
	!insertmacro Icon $9
	!insertmacro Line $9 122 36 $Big ${INK} "${NAME}"
	!insertmacro Line $9 160 22 $Normal ${DIM} "$(WORKING)"
	SetDetailsPrint none
!macroend

; ---------------------------------------------------------------- The app must not run while its file is replaced

!macro CloseApp UN
Function ${UN}closeApp
	StrCpy $1 0
	${Do}
		FindWindow $0 "BeamServ-UI" "" ; the class of its window, see cmd/beamserv-ui-app/frame_windows.go
		${If} $0 <> 0
		${AndIf} $1 = 0
			System::Call 'user32::PostMessage(p r0, i ${WM_CLOSE}, p 0, p 0)' ; it asks if servers are running
		${EndIf}
		ClearErrors
		${If} $0 = 0
			${IfNot} ${FileExists} "$INSTDIR\${NAME}.exe"
				Return
			${EndIf}
			FileOpen $2 "$INSTDIR\${NAME}.exe" a ; fails as long as it runs
			${IfNot} ${Errors}
				FileClose $2
				Return
			${EndIf}
		${EndIf}
		Sleep 250
		IntOp $1 $1 + 1
		${If} $1 > 160
			${If} ${Silent}
				SetErrorLevel 3
				Quit
			${EndIf}
			MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(CLOSE_FIRST)" IDRETRY +2
			Quit
			StrCpy $1 0
		${EndIf}
	${Loop}
FunctionEnd
!macroend
!insertmacro CloseApp ""
!insertmacro CloseApp "un."

; ---------------------------------------------------------------- Installing

Function .onInit
	StrCpy $WithLink 1
	ReadRegStr $0 HKCU "${ENTRY}" InstallLocation
	${If} $0 != ""
	${AndIfNot} ${FileExists} "$DESKTOP\${NAME}.lnk"
		StrCpy $WithLink 0 ; as it was before
	${EndIf}
	${If} ${Silent}
		StrCpy $WithLink 0
	${EndIf}
FunctionEnd

Function .onGUIInit
	!insertmacro Window
FunctionEnd

Function choose
	!insertmacro Page "${NAME}" "${PUBLISHER}  ·  ${VERSION}"
	!insertmacro Text 40 206 290 20 0x8200 $Normal ${DIM} ${BG} "$INSTDIR"
	StrCpy $Path $0
	!insertmacro Text 330 206 90 20 0x202 $Normal ${ACCENT} ${BG} "$(CHANGE)"
	${NSD_OnClick} $0 chooseFolder
	!insertmacro Checkbox 238 "$(DESKTOP_LINK)" switchDesktop
	!insertmacro ShowTick $WithLink
	!insertmacro Button 294 "$(INSTALL)" next
	!insertmacro Hide 1
	!insertmacro Hide 2
	!insertmacro Hide 3
	nsDialogs::Show
FunctionEnd

Function next
	Pop $0
	SendMessage $HWNDPARENT 0x408 1 0 ; goes to the next page
FunctionEnd

Function chooseFolder
	Pop $0
	nsDialogs::SelectFolderDialog "" "$INSTDIR"
	Pop $0
	${If} $0 == error
		Return
	${EndIf}
	StrLen $1 "\${NAME}"
	StrCpy $1 $0 "" -$1
	${If} $1 != "\${NAME}"
		StrCpy $0 "$0\${NAME}"
	${EndIf}
	StrCpy $INSTDIR $0
	SendMessage $Path ${WM_SETTEXT} 0 "STR:$INSTDIR"
FunctionEnd

Function switchDesktop
	Pop $0
	IntOp $WithLink 1 - $WithLink
	!insertmacro ShowTick $WithLink
FunctionEnd

Function progress
	!insertmacro Progress
FunctionEnd

Section
	Call closeApp
	SetOutPath "$INSTDIR"
	File "/oname=${NAME}.exe" "${PROGRAM}"
	WriteUninstaller "$INSTDIR\Uninstall.exe"
	CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\${NAME}.exe"
	${If} $WithLink = 1
		CreateShortcut "$DESKTOP\${NAME}.lnk" "$INSTDIR\${NAME}.exe"
	${ElseIfNot} ${Silent}
		Delete "$DESKTOP\${NAME}.lnk"
	${EndIf}

	; What Windows shows under "Installed apps"
	WriteRegStr HKCU "${ENTRY}" DisplayName "${NAME}"
	WriteRegStr HKCU "${ENTRY}" Publisher "${PUBLISHER}"
	WriteRegStr HKCU "${ENTRY}" DisplayVersion "${VERSION}"
	WriteRegStr HKCU "${ENTRY}" DisplayIcon "$INSTDIR\${NAME}.exe"
	WriteRegStr HKCU "${ENTRY}" InstallLocation "$INSTDIR"
	WriteRegStr HKCU "${ENTRY}" UninstallString '"$INSTDIR\Uninstall.exe"'
	WriteRegStr HKCU "${ENTRY}" QuietUninstallString '"$INSTDIR\Uninstall.exe" /S'
	WriteRegStr HKCU "${ENTRY}" URLInfoAbout "${SITE}"
	WriteRegStr HKCU "${ENTRY}" HelpLink "${SITE}/issues"
	WriteRegDWORD HKCU "${ENTRY}" NoModify 1
	WriteRegDWORD HKCU "${ENTRY}" NoRepair 1
	SectionGetSize 0 $0
	WriteRegDWORD HKCU "${ENTRY}" EstimatedSize $0
SectionEnd

Function ready
	!insertmacro Page "${NAME}" "$(READY)"
	!insertmacro Button 238 "$(OPEN)" openApp
	!insertmacro Text 40 302 380 22 0x201 $Normal ${DIM} ${BG} "$(DONE)"
	${NSD_OnClick} $0 next
	!insertmacro Hide 1
	!insertmacro Hide 2
	!insertmacro Hide 3
	nsDialogs::Show
FunctionEnd

Function openApp
	SetOutPath "$INSTDIR"
	Exec '"$INSTDIR\${NAME}.exe"'
	Call next
FunctionEnd

; ---------------------------------------------------------------- Removing

Function un.onGUIInit
	!insertmacro Window
FunctionEnd

Function un.onInit
	StrCpy $Everything 0
FunctionEnd

Function un.choose
	!insertmacro Page "${NAME}" "$(REMOVE_ASK)"
	!insertmacro Checkbox 218 "$(REMOVE_DATA)" un.switchEverything
	!insertmacro ShowTick $Everything
	!insertmacro Button 268 "$(REMOVE)" un.next
	!insertmacro Text 40 330 380 22 0x201 $Normal ${DIM} ${BG} "$(CANCEL)"
	${NSD_OnClick} $0 un.cancel
	!insertmacro Hide 1
	!insertmacro Hide 2
	!insertmacro Hide 3
	nsDialogs::Show
FunctionEnd

Function un.next
	Pop $0
	SendMessage $HWNDPARENT 0x408 1 0
FunctionEnd

Function un.cancel
	Pop $0
	SendMessage $HWNDPARENT ${WM_CLOSE} 0 0
FunctionEnd

Function un.switchEverything
	Pop $0
	IntOp $Everything 1 - $Everything
	!insertmacro ShowTick $Everything
FunctionEnd

Function un.progress
	!insertmacro Progress
FunctionEnd

Section Uninstall
	Call un.closeApp
	Delete "$INSTDIR\${NAME}.exe"
	Delete "$INSTDIR\${NAME}.exe.old" ; kept by an update
	Delete "$INSTDIR\${NAME}.exe.new"
	Delete "$INSTDIR\Uninstall.exe"
	RMDir "$INSTDIR" ; only if nothing else is in it
	Delete "$SMPROGRAMS\${NAME}.lnk"
	Delete "$SMSTARTUP\${NAME}.lnk"
	Delete "$DESKTOP\${NAME}.lnk"
	DeleteRegKey HKCU "${ENTRY}"
	${If} $Everything = 1
		RMDir /r "$LOCALAPPDATA\${NAME}"
	${EndIf}
SectionEnd
