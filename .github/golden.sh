#!/usr/bin/env bash
# golden.sh runs the golden flows of the web client in a real browser, then once more each that did not pass;
# DECK_SCREENSHOTS keeps the pictures of each try. A flow is a test of tests/scenarios/browser; it builds web/dist first
# when the client's sources are newer.
set -euo pipefail
flows=(
  TestRealBrowserSignsInWithAPasskey                    # sign-in by the code of a link, then by a passkey
  TestRealBrowserClientKeepsWhatItShows                 # a module screen, a document, a lost and restored connection
  TestRealBrowserWebClientII                            # forms, a file, a setting
  TestRealBrowserAPressAsksAndTheAnswerComesToTheFeed   # a press, its process, its question, the answer, the feed
  TestRealBrowserPressAnswersItsAsk                     # a press whose call waits for yes over the screen
  TestRealBrowserMasterChat                             # a chat turn with the reply of a fake
  TestRealBrowserARequestInWords                        # the request card, in the language of its topic
  TestRealBrowserRussianTodayAndChat                    # the client in the language of the settings
  TestRealBrowserRightsByModuleAndByRightRevokeAtOneTap # the rights screen
  TestRealBrowserTheHomeIsArrangedLikeAPhone            # the phone width
  TestPairingPromptOverTheDialog                        # the passkey prompt of a pairing link above its dialog
  TestRealBrowserThemeCorners                           # the corners of a card and the chat panel by their parts
  TestRealBrowserTileDragAppliesOnDrop                  # a dragged tile moves nothing before the drop
  TestRealBrowserModuleHeadBackAndMenu                  # a module's head: name once, menu on the right
  TestRealBrowserRunsFilterSurvivesReload               # the model filter of Runs in the address, kept by a reload
  TestRealBrowserTheProcessPageReadsQuietly             # a running agent's page: folded calls, copy, scroll kept
  TestRealBrowserTheChatIsLight                         # the light chat: model marks, one line a call, folded processes
  TestRealBrowserAWorkToldInItsTopic                    # a done work told whole in its topic, computer and phone
  TestRealBrowserChatRepliesWithAQuote                  # a reply quotes a fragment and scrolls to its original
  TestRealBrowserWebClient                              # the client drawn from deck's protocol, its pages and refusals
  TestRealBrowserAScreenFromTheProtocolAlone            # a screen drawn by the protocol's adapter and registry alone
  TestRealBrowserTenQuickPressesEachGetAnAnswer         # ten quick presses, each busy at once, none sent twice
  TestRealBrowserFallbacksOpenAtOnce                    # the dialog of a work's fallbacks reads only itself
  TestRealBrowserPressesShowNothingOverTheIsland        # a good press tells nothing on top, a failed one under its button
  TestRealBrowserMasterShowsBlocks                      # a reply shows a form, options, a table and a chart
  TestRealBrowserSurfacesWearTheirMaterials             # CSS draws every surface, a screen change fades, text selectable
  TestRealBrowserReducedMotionCutsAScreenChange         # under reduced motion a screen change is a cut
  TestRealBrowserAWidgetWithoutItsSkinShowsTheSameDataAndButtons # a widget shows the same with its skin, none or a broken one
  TestRealBrowserGlass                                  # glass blurs behind by its material, a block stays solid
  TestRealBrowserThemeStylesTheCards                    # the cards wear a theme's cards, background and grid
  TestRealBrowserABrokenShaderFallsBack                 # a looping or broken shader of a skin falls back to its level 1
  TestRealBrowserWidgetsFitTheirCards                   # cards of every size hold what they show, computer and phone
  TestRealBrowserAFolderGivesBackItsItems               # a folder of cards made, emptied, renamed, deleted, kept by a reload
  TestRealBrowserOneAskCardEverywhere                   # one ask card in the island, a row of Today and the chat
  TestRealBrowserTheTurnSaysWhatItDoes                  # the running turn says what it does, a retry names the other provider
  TestRealBrowserChatFitsItsContainer                   # the chat beside the screen keeps its composer in view
  TestRealBrowserIslandGrowsForAnAsk                    # the island grows into an ask's card and folds to its count
  TestRealBrowserIslandOnAPhone                         # the island on a phone and its stack of asks
  TestRealBrowserIslandHoldsAStackOfAsks                # asks in a row keep the island open, a press outside folds it
  TestRealBrowserTheIslandIsACapsule                    # the black capsule morphs into Today and an ask and back
  TestRealBrowserTheIslandCentresOnTheColumn            # the island centres on the screen's column as the chat slides
  TestRealBrowserStoppedRunsLeaveTheIsland              # runs stopped by the owner leave the island calm
  TestRealBrowserTodayUnfoldsFromTheIsland              # Today unfolds from the island over every screen
  TestRealBrowserAnOldLinkOpensToday                    # the old address of Today opens the desktop with Today unfolded
  TestRealBrowserADraftWaitsInTheIsland                 # an imported starter waits to be enabled in the island and Today
  TestRealBrowserDekiAndMotion                          # Deki's poses, a card grown into its screen and back
  TestRealBrowserMascotPlaysItsStates                   # the mascot's frames at rest and waiting for a decision
  TestRealBrowserOneAccent                              # one filled button at most on Today and the chat
  TestRealBrowserTheMasterShowsAScreen                  # the master moves the page to a module's tab when asked
  TestRealBrowserTheDock                                # the dock: desktop, pinned and open modules, "+N", Deki, the gear
  TestRealBrowserTheDockStaysStill                      # the dock keeps its height, icons and centre between screens
  TestRealBrowserAModuleIsPinnedFromItsCard             # a card's menu pins a module to the dock and unpins it
  TestRealBrowserTheGearUnfoldsDecksScreens             # the gear unfolds Today, deck's and the master's screens
  TestRealBrowserSettings                               # the Settings screen, its wizard and list
  TestRealBrowserAnOldLinkOpensLook                     # the old address of Look opens Settings at Look
  TestRealBrowserTheChatSlidesIn                        # Deki's press slides the chat in and out, the dock with the column
  TestRealBrowserTheGridLaysOutOnce                     # the desktop's widgets laid out once as the chat slides
  TestRealBrowserLaterHidesAnAskEverywhere              # Later sets an ask aside in the island, Today and the chat
  TestRealBrowserTheIslandGrowsOnceForANewAsk           # a new ask grows the island once, not on a move or a reload
  TestRealBrowserANewAskOnlyCountsWhileOneWaits         # a new ask only counts while a folded one waits
  TestRealBrowserAFolderAndAnEmptyCardShowTheirNames    # a folder's tile and a plain card show their names
  TestRealBrowserAnEmptyDesktopOffersTheStarters        # an empty desktop offers the starters, one added comes as a draft
  TestRealBrowserAModuleInAFolderIsPinned               # a module in an opened folder is pinned to the dock
  TestRealBrowserACardResizesFromAnySide                # a card grows by its left and bottom edge while placing
  TestRealBrowserSignInHappensWhereItIsPressed          # a card's Sign in opens its dialog, an empty field is marked
  TestRealBrowserLargeTextScalesEveryPart               # large text grows chips, the dock and stats; icon buttons 44 px
  TestRealBrowserACustomBlockWearsTheThemesRadius       # a custom block wears the theme's radius and the large font
  TestRealBrowserScheduleInThePickedLook                # Schedule: next runs, a period pick, error links land on failed runs
  TestRealBrowserDoneWithoutYouIsLabelledWithTwoTabs    # Done without you, labelled, opens a window of two tabs
  TestRealBrowserTodayIsCompact                         # Today on a phone: labelled buttons at a row's end, text wraps
  TestRealBrowserEveryCardWearsOneShell                 # every card wears the theme's one shell, whatever its skin
  TestRealBrowserPickingAModelOnMemoryStaysOnMemory     # a model picked on Memory saves and stays on Memory
  TestRealBrowserACardShowsTheFieldsThatFitItsHeight    # a taller card shows more blocks, none past its edge
  TestRealBrowserAChartFillsTheRoomBelow                # a chart under a stat fills the card's room below
  TestRealBrowserALongValueWraps                        # a long value wraps whole, no ellipsis
  TestRealBrowserACardWithNoFieldsShowsItsCover         # a card with no blocks shows its cover, name and state
  TestRealBrowserCardsInARowShareOneHeight              # numbers in a row stand one height, one wrapping
  TestRealBrowserAnEmptyBlockIsNotDrawn                 # an empty list draws nothing, one with its empty text says it
  TestRealBrowserAWidgetRowOpensItsSiteInANewTab        # a widget's row opens its site in a new tab, deck's page stays
  TestRealBrowserTenWidgetsStayQuick                    # ten widgets draw at once, a change of one draws only its card
  TestRealBrowserMovesStayQuick                         # a module's open and close, a return and a load within budget
  TestRealBrowserTheThemeTimesTheMotion                 # a loaded screen's rise and a dialog take the theme's motion
  TestRealBrowserCockpitHistory                         # History in Today's head keeps its place as lists come in
  TestRealBrowserReducedMotionIsOneSwitch               # deck's switch and the system's reduce motion alike
  TestRealBrowserEveryMoveIsOneTransition               # every screen change is one transition of its kind
  TestRealBrowserAModuleHasItsArrowBack                 # a module's arrow back on computer and tablet
  TestRealBrowserAWindowNeverScrolls                    # a window fits its body, never the page scrolls
  TestRealBrowserADialogDrawsNoShell                    # a dialog opened by address draws no shell behind
  TestRealBrowserADialogOpensAtOnce                     # a dialog opens in the press's frame
  TestRealBrowserTheIslandOpensOnce                     # a press grows the island at once, one morph
  TestRealBrowserTheChatSlidesSmoothly                  # the chat slides in and out with no long frame of the page
  TestRealBrowserTheDesktopFollowsTheChat               # the desktop lays out again as the chat closes
  TestRealBrowserAnOpenHearsAChangeBeforeItsScreen      # a change before a screen mounts is read once it is drawn
  TestRealBrowserAFilterAnswersAtOnce                   # a filter at the top answers at once, side blocks too
  TestRealBrowserAPressShowsNoDone                      # a press that ends with no line shows nothing
  TestRealBrowserAChatButtonLeavesItsPrompt             # a chat button leaves its prompt in the composer
  TestRealBrowserEveryFullViewHasBack                   # a document, a picture and a folder each have a way back
  TestRealBrowserMemoryTab                              # Memory apart from Files, a module picked, its facts
  TestRealBrowserTheModelsTabActsFirst                  # account cards with their marks, used by, one set of buttons
  TestRealBrowserScheduleAndSpendRead                   # Spent's totals of the period first, Schedule's next runs
  TestRealBrowserACardKeepsItsSizeAcrossWidths          # one cell is 208x184 at every width, grown by the large font
  TestRealBrowserACardKeepsItsWidgetWhileTheLanguageChanges # a card keeps its widget until its read in the new language
  TestRealBrowserALongLogDrawsWhatShows                 # 5 000 lines of a log draw only near the view
  TestRealBrowserAPulseDrawsOnlyItsCount                # a failed run redraws only the menu's pulse
  TestRealBrowserControlsShareOneHeight                 # a button, an icon button and a field of one size stand one height
  TestRealBrowserEveryShadowIsALevel                    # every shadow is one of the theme's three levels
  TestRealBrowserMovesEndWhereTheyStand                 # each move ends where its parts stand; exits on ease-in
  TestRealBrowserNothingStandsPastItsCard               # at every roundness and a large font a card holds its parts
  TestRealBrowserPushesTurnOnAndOff                     # this device's pushes turn on and off
  TestRealBrowserRowTonesWearTheTheme                   # a row's tone wears the theme's colour in both schemes
  TestRealBrowserTheCardsRefresh                        # the cards refresh while the master runs
  TestRealBrowserTheChatSuggests                        # a new topic suggests the module's commands
  TestRealBrowserTheIslandRowHasOneSizePerLevel         # the row of what runs has one size a level
  TestRealBrowserTheLogAttachesAFile                    # the clip under a log attaches a file
  TestRealBrowserTheLookOffersDeki                      # the Look's buttons open the chat with their draft
  TestRealBrowserABarChartDrawsBars                     # a bar chart draws its bars and its days
  TestRealBrowserACardWithNoDataShowsItsState           # a card with no data says its state
  TestRealBrowserADialogKeepsItsDraftButNoSecret        # a dialog keeps its draft, never a secret
  TestRealBrowserAFilterSaysItsValuesAsTheTable         # a filter says its values as the table does
  TestRealBrowserAFolderNamesItselfAfterItsFirstModule  # a folder takes the name of its first module
  TestRealBrowserAModuleTakesATask                      # a module takes a task from its card
  TestRealBrowserAStatWithNoIconDrawsNoTile             # a stat with no icon draws no tile
  TestRealBrowserAWallpaperUploadsByThePicker           # a wallpaper uploads by the browser's picker
  TestRealBrowserAnAccountRenamesInPlace                # an account renames in place
  TestRealBrowserAnEntityCardIsOneComponent             # every entity is one card with its actions
  TestRealBrowserArrangingMovesNoCard                   # arranging moves no card by itself
  TestRealBrowserBackOnAPhone                           # Back on a phone returns where it came from
  TestRealBrowserBackReturnsWhereTheOwnerCameFrom       # Back returns where the owner came from
  TestRealBrowserDekisHeadSaysItsNameOnce               # Deki's head says its name once
  TestRealBrowserFailedRunsOpenHealth                   # failed runs open Health
  TestRealBrowserFallbacksAreTheChain                   # fallbacks are the chain in order
  TestRealBrowserFiltersFoldUnderMore                   # filters fold under More, set ones stand as chips
  TestRealBrowserLookSetsTheRoundness                   # the Look slides the theme's roundness
  TestRealBrowserSpendWithNothingPaidDrawsNoChart       # Spend with nothing paid draws no chart
  TestRealBrowserTheFirstFiveMinutes                    # an empty deck to Deki's first answer by presses
  TestRealBrowserTheIslandAnswersWithTheChoices         # the island answers with the choices
  TestRealBrowserTheIslandOpensAddAnAccount             # the island opens Add an account
)
pkg=./tests/scenarios/browser
all=$(IFS='|'; echo "${flows[*]}")
listed=$(go test -list "^($all)\$" "$pkg" | grep -c '^Test' || true)
[ "$listed" = "${#flows[@]}" ] || { echo "golden.sh: $listed of the ${#flows[@]} flows are tests of $pkg" >&2; exit 1; }
shots=${DECK_SCREENSHOTS:-}
log=$(mktemp)
try() {
  [ -z "$shots" ] || export DECK_SCREENSHOTS="$shots/$1"
  DECK_REAL_BROWSER=1 go test -count=1 -timeout 20m -v -run "^($2)\$" "$pkg" 2>&1 | tee "$log"
}
# unpassed prints the flows of $1 with no PASS in the log, as one -run pattern; a skipped flow did not pass.
unpassed() {
  local passed
  passed=$(grep -oE '^--- PASS: Test[A-Za-z0-9_]+' "$log" | awk '{print $3}' || true)
  tr '|' '\n' <<<"$1" | { grep -vxF -f <(echo "${passed:-none}") || true; } | paste -sd '|' -
}
try 1 "$all" && [ -z "$(unpassed "$all")" ] && exit 0
again=$(unpassed "$all")
again=${again:-$all}
echo "golden.sh: once more: $again"
try 2 "$again" && [ -z "$(unpassed "$again")" ] && exit 0
left=$(unpassed "$again"); echo "golden.sh: did not pass: ${left:-the package of the flows}" >&2
exit 1
