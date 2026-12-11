package routes

import (
	json "encoding/json"
	time "time"

	fiber "github.com/gofiber/fiber/v3"

	apidoc "sudoku/server/apidoc"
	models "sudoku/server/models"
	security "sudoku/server/security"
)

// The sudoku endpoints are storage for a signed-in player: settings, games in
// progress, finished results, and the play journal. The game itself --
// generating, grading, checking, hints -- runs entirely in static/js/, and a
// signed-out player gets the same game with localStorage standing in for all
// of this.

type sudokuSettingsReply struct {
	Settings *map[string]any `json:"settings" jsonschema_description:"Each setting's value (a bool, or a whole number for hint_level), or null when this account never saved any."`
}

// @route("GET /api/sudoku/settings", summary="Your game settings",
//     tag="Sudoku",
//     description="The switches from the game's Settings dialog, as last saved by this account. null when "
//         "never saved, so a browser knows to push its own up instead of adopting an empty set.",
//     mcp="sudoku_get_settings", read_only=True,
// )
func ( handlers *Handlers ) getSudokuSettings( c fiber.Ctx , in *apidoc.None ) ( reply *sudokuSettingsReply , err error ) {
	settings , err := models.GetSudokuSettings( handlers.store( c ) , security.UserFrom( c ).ID )
	if err != nil { return }
	reply = &sudokuSettingsReply{}
	if settings != nil { reply.Settings = &settings.Values }
	return
}

type saveSudokuSettingsRequest struct {
	Settings map[string]any `json:"settings" jsonschema_description:"Setting name to value. Names: check_guesses, start_auto_candidate, show_error_counter, show_timer, highlight_conflicts, highlight_row_col, highlight_box, highlight_identical, sound_on_solve, board_only (bools) and hint_level (1-4)." error:"settings must be an object"`
}

// @route("POST /api/sudoku/settings", summary="Save your game settings",
//     tag="Sudoku",
//     description="Replace this account's game settings. An unknown name, or a value of the wrong kind, "
//         "is refused.",
//     mcp="sudoku_save_settings",
// )
func ( handlers *Handlers ) saveSudokuSettings( c fiber.Ctx , in *saveSudokuSettingsRequest ) ( reply *okReply , err error ) {
	if models.ValidSudokuSettings( in.Settings ) == false {
		err = refuse( fiber.StatusBadRequest , "unknown setting" )
		return
	}
	if err = models.SaveSudokuSettings( handlers.store( c ) , security.UserFrom( c ).ID , in.Settings ); err != nil { return }
	reply = &okReply{ Ok: true }
	return
}

type sudokuGamesReply struct {
	CurrentID string               `json:"current_id" jsonschema_description:"The game this account last had open, or empty."`
	Games     []*models.SavedGame  `json:"games" jsonschema_description:"Newest first. state is the browser's own serialized game."`
	Paged
}

// @route("GET /api/sudoku/games", summary="Your saved games",
//     tag="Sudoku",
//     description="Games in progress, newest first, a page at a time: at most 20 are kept, and the "
//         "current one is never dropped. next is the offset of the following page, or null on the last one.",
//     mcp="sudoku_list_games", read_only=True,
// )
func ( handlers *Handlers ) listSudokuGames( c fiber.Ctx , in *Page ) ( reply *sudokuGamesReply , err error ) {
	record , err := models.GetSavedGames( handlers.store( c ) , security.UserFrom( c ).ID )
	if err != nil { return }
	reply = &sudokuGamesReply{ CurrentID: record.CurrentID }
	reply.Games , reply.Paged = cutPage( models.SortedSavedGames( record ) , *in )
	return
}

type saveSudokuGameRequest struct {
	ID          string          `json:"id" jsonschema:"minLength=1,maxLength=80" jsonschema_description:"The game id: d-<date>-<difficulty> for a daily, r-<code>-<difficulty> for any other." error:"invalid game id"`
	UpdatedAt   int64           `json:"updated_at" jsonschema:"minimum=1" jsonschema_description:"When it last changed, unix milliseconds. The newest copy wins." error:"invalid updated_at"`
	State       json.RawMessage `json:"state" jsonschema_description:"The serialized game, a JSON object of at most 8 KB." error:"invalid game state"`
	MakeCurrent bool            `json:"make_current,omitempty" jsonschema_description:"Make this the game the account has open."`
}

type saveSudokuGameReply struct {
	Ok     bool `json:"ok"`
	Stored bool `json:"stored" jsonschema_description:"false when the server already held a newer copy; fetch the list to adopt it."`
}

// @route("POST /api/sudoku/games", summary="Save a game in progress",
//     tag="Sudoku",
//     description="Store one game unless a newer copy (by updated_at) is already stored, which is how two "
//         "devices playing the same puzzle avoid trampling each other.",
//     mcp="sudoku_save_game",
// )
func ( handlers *Handlers ) saveSudokuGame( c fiber.Ctx , in *saveSudokuGameRequest ) ( reply *saveSudokuGameReply , err error ) {
	if models.ValidSudokuGameID( in.ID ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid game id" )
		return
	}
	if models.ValidSudokuState( in.State ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid game state" )
		return
	}
	// The timestamp decides which device's copy wins, so one far in the
	// future would freeze a game against every later save. A day of slack
	// covers any honest clock skew.
	if in.UpdatedAt > time.Now().Add( 24 * time.Hour ).UnixMilli() {
		err = refuse( fiber.StatusBadRequest , "invalid updated_at" )
		return
	}
	stored , err := models.SaveGame( handlers.store( c ) , security.UserFrom( c ).ID , &models.SavedGame{
		ID:        in.ID,
		UpdatedAt: in.UpdatedAt,
		State:     in.State,
	} , in.MakeCurrent )
	if err != nil { return }
	reply = &saveSudokuGameReply{ Ok: true , Stored: stored }
	return
}

type sudokuResultsReply struct {
	Results []models.SudokuResult `json:"results" jsonschema_description:"Oldest first; the most recent 2000 are kept."`
	Paged
}

// @route("GET /api/sudoku/results", summary="Your finished games",
//     tag="Sudoku",
//     description="How each finished puzzle ended, oldest first, a page at a time. The Stats screen turns "
//         "the whole list into streaks and averages. next is the offset of the following page, or null on "
//         "the last one.",
//     mcp="sudoku_list_results", read_only=True,
// )
func ( handlers *Handlers ) listSudokuResults( c fiber.Ctx , in *Page ) ( reply *sudokuResultsReply , err error ) {
	results , err := models.GetSudokuResults( handlers.store( c ) , security.UserFrom( c ).ID )
	if err != nil { return }
	reply = &sudokuResultsReply{}
	reply.Results , reply.Paged = cutPage( results , *in )
	return
}

type addSudokuResultsRequest struct {
	Results []models.SudokuResult `json:"results" jsonschema:"minItems=1,maxItems=100" jsonschema_description:"1-100 results. One a game already has is skipped." error:"expected 1-100 results"`
}

type addSudokuResultsReply struct {
	Ok    bool `json:"ok"`
	Added int  `json:"added" jsonschema_description:"How many were new."`
}

// @route("POST /api/sudoku/results", summary="Record finished games",
//     tag="Sudoku",
//     description="Add how one or more puzzles ended. A game has exactly one result, so sending one again "
//         "adds nothing: a browser uploads everything it finished while signed out this way.",
//     mcp="sudoku_add_results",
// )
func ( handlers *Handlers ) addSudokuResults( c fiber.Ctx , in *addSudokuResultsRequest ) ( reply *addSudokuResultsReply , err error ) {
	if len( in.Results ) == 0 || len( in.Results ) > models.SudokuMaxResultsPerPost {
		err = refuse( fiber.StatusBadRequest , "expected 1-100 results" )
		return
	}
	for index := range in.Results {
		if models.ValidSudokuResult( &in.Results[ index ] ) == false {
			err = refuse( fiber.StatusBadRequest , "invalid result" )
			return
		}
	}
	user := security.UserFrom( c )
	added , err := models.AddSudokuResults( handlers.store( c ) , user.ID , in.Results )
	if err != nil { return }
	for _ , result := range added {
		handlers.Webhooks.EmitAs( handlers.store( c ) , webhookActor( c ) , models.EventSudokuGameFinished , map[string]any{
			"user_id": user.ID , "game_id": result.GameID , "kind": result.Kind , "difficulty": result.Difficulty ,
			"outcome": result.Outcome , "seconds": result.Seconds ,
		} )
	}
	reply = &addSudokuResultsReply{ Ok: true , Added: len( added ) }
	return
}

type sudokuJournalRequest struct {
	SessionID string                `json:"session_id" jsonschema:"minLength=8,maxLength=32" jsonschema_description:"The browser tab's visit id, 8-32 lowercase letters and digits." error:"invalid session id"`
	GameID    string                `json:"game_id" jsonschema:"minLength=1,maxLength=80" error:"invalid game id"`
	Events    []models.JournalEvent `json:"events" jsonschema:"minItems=1,maxItems=500" jsonschema_description:"1-500 events, each with its per-visit sequence number s. One already stored is skipped." error:"expected 1-500 events"`
}

type sudokuJournalReply struct {
	Ok       bool `json:"ok"`
	Added    int  `json:"added"`
	Keyframe bool `json:"keyframe" jsonschema_description:"Whether the journal has a starting board. false asks the browser to send a fresh keyframe."`
}

// @route("POST /api/sudoku/journal", summary="Append to your play journal",
//     tag="Sudoku",
//     description="Record moves made in one game, for the admin's play history and replay. Events already "
//         "stored are skipped, so a browser resends anything it has not seen acknowledged.",
//     mcp="sudoku_append_journal",
// )
func ( handlers *Handlers ) appendSudokuJournal( c fiber.Ctx , in *sudokuJournalRequest ) ( reply *sudokuJournalReply , err error ) {
	if models.ValidSudokuSessionID( in.SessionID ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid session id" )
		return
	}
	if models.ValidSudokuGameID( in.GameID ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid game id" )
		return
	}
	if len( in.Events ) == 0 || len( in.Events ) > models.SudokuMaxJournalEventsPerPost {
		err = refuse( fiber.StatusBadRequest , "expected 1-500 events" )
		return
	}
	for index := range in.Events {
		if models.ValidJournalEvent( &in.Events[ index ] ) == false {
			err = refuse( fiber.StatusBadRequest , "invalid event" )
			return
		}
	}
	added , keyframe , err := models.AppendJournal( handlers.store( c ) , security.UserFrom( c ).ID , in.SessionID , c.Get( "User-Agent" ) , in.GameID , in.Events )
	if err != nil { return }
	reply = &sudokuJournalReply{ Ok: true , Added: added , Keyframe: keyframe }
	return
}

type sudokuFeaturesReply struct {
	Features models.SudokuFeatureSet `json:"features"`
}

// @route("GET /api/sudoku/features", summary="Which game features you may use",
//     tag="Sudoku",
//     description="Hints, Auto Candidate, Check and Reveal: each true unless an admin switched it off for "
//         "this account.",
//     mcp="sudoku_get_features", read_only=True,
// )
func ( handlers *Handlers ) getSudokuFeatures( c fiber.Ctx , in *apidoc.None ) ( reply *sudokuFeaturesReply , err error ) {
	features , err := models.GetSudokuFeatures( handlers.store( c ) , security.UserFrom( c ).ID )
	if err != nil { return }
	reply = &sudokuFeaturesReply{ Features: features }
	return
}
