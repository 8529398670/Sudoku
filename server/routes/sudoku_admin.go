package routes

import (
	bytes "bytes"
	json "encoding/json"
	errors "errors"
	strconv "strconv"
	time "time"

	fiber "github.com/gofiber/fiber/v3"

	db "sudoku/server/db"
	logs "sudoku/server/logs"
	models "sudoku/server/models"
	security "sudoku/server/security"
)

// The admin's side of the game: which features a player may use, and their
// play history -- visits, games, one game's journal for the Replay screen,
// and zip downloads. Every route is about one account, so every one follows
// the ladder (models.MayActOn): any admin for ordinary and viewer accounts,
// only the owner for another admin's, nobody but the owner for the owner's.

// sudokuTarget refuses before anything is read when the caller may not act
// on the account, and answers it otherwise.
func ( handlers *Handlers ) sudokuTarget( c fiber.Ctx , user_id uint64 , what string ) ( user *models.User , refused *refusal ) {
	actor := security.ActorFrom( c )
	if refused = actOnRefusal( models.MayActOn( handlers.store( c ) , actor.User.ID , user_id ) , what ); refused != nil { return }
	user , get_err := models.GetUser( handlers.store( c ) , user_id )
	if get_err != nil {
		refused = refuse( fiber.StatusNotFound , "no such user" )
	}
	return
}

// @route("GET /api/admin/users/{user_id}/sudoku/features", summary="A player's game features",
//     tag="Sudoku admin", role=ADMIN, errors=(404,),
//     description="Which of Hints, Auto Candidate, Check and Reveal an account may use.",
//     mcp="admin_get_sudoku_features", read_only=True,
// )
func ( handlers *Handlers ) getUserSudokuFeatures( c fiber.Ctx , in *userIDPath ) ( reply *sudokuFeaturesReply , err error ) {
	user , refused := handlers.sudokuTarget( c , in.UserID , "read the game features of" )
	if refused != nil {
		err = refused
		return
	}
	features , err := models.GetSudokuFeatures( handlers.store( c ) , user.ID )
	if err != nil { return }
	reply = &sudokuFeaturesReply{ Features: features }
	return
}

type setSudokuFeaturesRequest struct {
	userIDPath
	models.SudokuFeatureChange
}

// @route("POST /api/admin/users/{user_id}/sudoku/features", summary="Switch a player's game features",
//     tag="Sudoku admin", role=ADMIN, errors=(404,),
//     description="Switch Hints, Auto Candidate, Check or Reveal on (true) or off (false) for one account. "
//         "A feature left out stays as it is. A switched-off feature is not drawn on the Play screen.",
//     mcp="admin_set_sudoku_features",
// )
func ( handlers *Handlers ) setUserSudokuFeatures( c fiber.Ctx , in *setSudokuFeaturesRequest ) ( reply *sudokuFeaturesReply , err error ) {
	if in.SudokuFeatureChange.Empty() {
		err = refuse( fiber.StatusBadRequest , "name at least one feature" )
		return
	}
	user , refused := handlers.sudokuTarget( c , in.UserID , "change the game features of" )
	if refused != nil {
		err = refused
		return
	}
	features , err := models.SetSudokuFeatures( handlers.store( c ) , user.ID , &in.SudokuFeatureChange )
	if err != nil { return }
	handlers.audit( c , logs.KindAdmin , "game features set" , fiber.Map{ "user_id": user.ID , "features": features } )
	reply = &sudokuFeaturesReply{ Features: features }
	return
}

type sudokuHistoryUser struct {
	ID          uint64 `json:"id"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

type sudokuHistoryGame struct {
	Summary *models.JournalSummary `json:"summary"`
	EndedAt int64                  `json:"ended_at" jsonschema_description:"Unix milliseconds, or 0 while still being played."`
	WallMs  int64                  `json:"wall_ms" jsonschema_description:"From the first move to the end, in milliseconds."`
	Link    string                 `json:"link" jsonschema_description:"The puzzle's path on this site."`
}

type sudokuHistoryGamesReply struct {
	User  sudokuHistoryUser   `json:"user"`
	Games []sudokuHistoryGame `json:"games" jsonschema_description:"Most recently started first."`
	Paged
}

// @route("GET /api/admin/users/{user_id}/sudoku/games", summary="A player's played games",
//     tag="Sudoku admin", role=ADMIN, errors=(404,),
//     description="Every puzzle an account has a play journal for, most recently started first, a page at a "
//         "time, each with its running totals (moves, mistakes, hints, time). next is the offset of the "
//         "following page, or null on the last one.",
//     mcp="admin_list_sudoku_games", read_only=True,
// )
func ( handlers *Handlers ) listUserSudokuGames( c fiber.Ctx , in *userHistoryRequest ) ( reply *sudokuHistoryGamesReply , err error ) {
	user , refused := handlers.sudokuTarget( c , in.UserID , "read the play history of" )
	if refused != nil {
		err = refused
		return
	}
	summaries , err := models.JournalSummaries( handlers.store( c ) , user.ID )
	if err != nil { return }
	rows := make( []sudokuHistoryGame , 0 , len( summaries ) )
	for _ , summary := range summaries {
		ended , wall_ms := models.GameEnd( summary )
		rows = append( rows , sudokuHistoryGame{
			Summary: summary,
			EndedAt: ended,
			WallMs:  wall_ms,
			Link:    models.SudokuSharePath( summary.Kind , summary.Date , summary.Difficulty , summary.Puzzle ),
		} )
	}
	reply = &sudokuHistoryGamesReply{ User: sudokuHistoryUser{ ID: user.ID , DisplayName: user.DisplayName , Role: user.Role } }
	reply.Games , reply.Paged = cutPage( rows , in.Page )
	return
}

type userHistoryRequest struct {
	userIDPath
	Page
}

type sudokuVisitRow struct {
	SessionID string   `json:"session_id"`
	StartedAt int64    `json:"started_at" jsonschema_description:"Unix milliseconds."`
	LastAt    int64    `json:"last_at" jsonschema_description:"Unix milliseconds."`
	Device    string   `json:"device" jsonschema_description:"Browser and system, such as Chrome on Android."`
	UserAgent string   `json:"user_agent"`
	Games     []string `json:"games" jsonschema_description:"Game ids played in this visit."`
	Events    int      `json:"events"`
}

type sudokuVisitsReply struct {
	Visits []sudokuVisitRow `json:"visits" jsonschema_description:"Most recent first."`
	Paged
}

// @route("GET /api/admin/users/{user_id}/sudoku/visits", summary="A player's visits",
//     tag="Sudoku admin", role=ADMIN, errors=(404,),
//     description="Each browser tab an account played in, most recent first, a page at a time: when, on "
//         "what device, and which games. next is the offset of the following page, or null on the last one.",
//     mcp="admin_list_sudoku_visits", read_only=True,
// )
func ( handlers *Handlers ) listUserSudokuVisits( c fiber.Ctx , in *userHistoryRequest ) ( reply *sudokuVisitsReply , err error ) {
	user , refused := handlers.sudokuTarget( c , in.UserID , "read the play history of" )
	if refused != nil {
		err = refused
		return
	}
	visits , err := models.Visits( handlers.store( c ) , user.ID )
	if err != nil { return }
	rows := make( []sudokuVisitRow , 0 , len( visits ) )
	for _ , visit := range visits {
		games := visit.Games
		if games == nil { games = []string{} }
		rows = append( rows , sudokuVisitRow{
			SessionID: visit.SessionID,
			StartedAt: visit.StartedAt,
			LastAt:    visit.LastAt,
			Device:    models.DeviceLabel( visit.UserAgent ),
			UserAgent: visit.UserAgent,
			Games:     games,
			Events:    visit.Events,
		} )
	}
	reply = &sudokuVisitsReply{}
	reply.Visits , reply.Paged = cutPage( rows , in.Page )
	return
}

type userGamePath struct {
	userIDPath
	GameID string `json:"game_id" path:"game_id" jsonschema:"minLength=1,maxLength=80" jsonschema_description:"A game id from admin_list_sudoku_games." error:"invalid game id"`
}

type sudokuJournalUser struct {
	ID          uint64 `json:"id"`
	DisplayName string `json:"display_name"`
}

type sudokuJournalReplyAdmin struct {
	User          sudokuJournalUser   `json:"user"`
	Journal       *models.GameJournal `json:"journal"`
	Devices       map[string]string   `json:"devices" jsonschema_description:"Visit id to device label."`
	FallbackState json.RawMessage     `json:"fallback_state,omitempty" jsonschema_description:"The saved game, when the journal never got its opening board: enough to replay from the givens."`
}

// @route("GET /api/admin/users/{user_id}/sudoku/games/{game_id}", summary="One game's play journal",
//     tag="Sudoku admin", role=ADMIN, errors=(404,),
//     description="Every move an account made in one puzzle, in order, with the cells each changed: what "
//         "the Replay screen steps through.",
//     mcp="admin_get_sudoku_journal", read_only=True,
// )
func ( handlers *Handlers ) getUserSudokuJournal( c fiber.Ctx , in *userGamePath ) ( reply *sudokuJournalReplyAdmin , err error ) {
	user , refused := handlers.sudokuTarget( c , in.UserID , "read the play history of" )
	if refused != nil {
		err = refused
		return
	}
	if models.ValidSudokuGameID( in.GameID ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid game id" )
		return
	}
	journal , load_err := models.GetJournal( handlers.store( c ) , user.ID , in.GameID )
	if errors.Is( load_err , db.ErrNotFound ) {
		err = refuse( fiber.StatusNotFound , "no such game" )
		return
	}
	if err = load_err; err != nil { return }
	visits , err := models.Visits( handlers.store( c ) , user.ID )
	if err != nil { return }
	reply = &sudokuJournalReplyAdmin{
		User:    sudokuJournalUser{ ID: user.ID , DisplayName: user.DisplayName },
		Journal: journal,
		Devices: map[string]string{},
	}
	for _ , visit := range visits {
		reply.Devices[ visit.SessionID ] = models.DeviceLabel( visit.UserAgent )
	}
	// A journal whose opening post was lost has no starting board. The
	// player's saved copy of the game still knows the puzzle and its
	// solution, which is enough for the replay to start from the givens.
	if journal.HasKeyframe() == false {
		if saved , saved_err := models.GetSavedGames( handlers.store( c ) , user.ID ); saved_err == nil && saved.Games[ in.GameID ] != nil {
			reply.FallbackState = saved.Games[ in.GameID ].State
		}
	}
	return
}

// @route("GET /api/admin/users/{user_id}/sudoku/download", summary="Download a player's play history",
//     tag="Sudoku admin", role=ADMIN, errors=(404,), reply_type="application/zip",
//     description="Every game's journal as a zip: summary.csv, sessions.csv, and per game its JSON and a "
//         "moves CSV, with times in US Eastern. README.txt inside says what each column is.",
//     reply_description="The zip, as an attachment",
//     mcp_http="A zip: MCP messages are JSON. admin_get_sudoku_journal gives one game's moves as JSON.",
// )
func ( handlers *Handlers ) downloadUserSudokuHistory( c fiber.Ctx , in *userIDPath ) ( err error ) {
	user , refused := handlers.sudokuTarget( c , in.UserID , "read the play history of" )
	if refused != nil {
		err = refused
		return
	}
	err = handlers.sendSudokuArchive( c , user , "" )
	return
}

// @route("GET /api/admin/users/{user_id}/sudoku/games/{game_id}/download", summary="Download one played game",
//     tag="Sudoku admin", role=ADMIN, errors=(404,), reply_type="application/zip",
//     description="One game's journal as a zip, in the same layout as the whole history's.",
//     reply_description="The zip, as an attachment",
//     mcp_http="A zip: MCP messages are JSON. admin_get_sudoku_journal gives the same moves as JSON.",
// )
func ( handlers *Handlers ) downloadUserSudokuGame( c fiber.Ctx , in *userGamePath ) ( err error ) {
	user , refused := handlers.sudokuTarget( c , in.UserID , "read the play history of" )
	if refused != nil {
		err = refused
		return
	}
	if models.ValidSudokuGameID( in.GameID ) == false {
		err = refuse( fiber.StatusBadRequest , "invalid game id" )
		return
	}
	err = handlers.sendSudokuArchive( c , user , in.GameID )
	return
}

// sendSudokuArchive answers with the zip for one game, or for every game
// when game_id is "".
func ( handlers *Handlers ) sendSudokuArchive( c fiber.Ctx , user *models.User , game_id string ) ( err error ) {
	summaries , err := models.JournalSummaries( handlers.store( c ) , user.ID )
	if err != nil { return }
	visits , err := models.Visits( handlers.store( c ) , user.ID )
	if err != nil { return }

	each := func( visit func( journal *models.GameJournal ) bool ) error {
		return models.AllJournals( handlers.store( c ) , user.ID , visit )
	}
	if game_id != "" {
		kept := []*models.JournalSummary{}
		for _ , summary := range summaries {
			if summary.GameID == game_id { kept = append( kept , summary ) }
		}
		if len( kept ) == 0 {
			err = refuse( fiber.StatusNotFound , "no such game" )
			return
		}
		summaries = kept
		sessions := map[string]bool{}
		for _ , session_id := range kept[ 0 ].Sessions { sessions[ session_id ] = true }
		played := []*models.Visit{}
		for _ , visit := range visits {
			if sessions[ visit.SessionID ] { played = append( played , visit ) }
		}
		visits = played
		each = func( visit func( journal *models.GameJournal ) bool ) ( each_err error ) {
			journal , load_err := models.GetJournal( handlers.store( c ) , user.ID , game_id )
			if load_err != nil {
				each_err = load_err
				return
			}
			visit( journal )
			return
		}
	}

	var buffer bytes.Buffer
	if err = models.WriteJournalArchive( &buffer , summaries , visits , each , handlers.Language.Get ); err != nil { return }
	handlers.audit( c , logs.KindAdmin , "play history downloaded" , fiber.Map{ "user_id": user.ID , "game_id": game_id } )
	name := "sudoku-history-user" + strconv.FormatUint( user.ID , 10 )
	if game_id != "" { name += "-" + game_id }
	name += "-" + time.Now().In( models.EasternZone() ).Format( "2006-01-02" ) + ".zip"
	c.Set( fiber.HeaderContentType , "application/zip" )
	c.Set( fiber.HeaderContentDisposition , `attachment; filename="` + name + `"` )
	err = c.Send( buffer.Bytes() )
	return
}
