package models

import (
	bytes "bytes"
	json "encoding/json"
	testing "testing"
)

// The player's own parts in a transfer and in a moved delete (AUTH-87,
// AUTH-89): settings, games and results move; features, journal and visits
// stay NotCopied and the plain delete removes them.

func TestSudokuTransferMovesSettingsGamesAndResults( t *testing.T ) {
	source := testStore( t )
	target := testStore( t )
	alice , err := CreateUser( source , "Alice" , RoleUser )
	if err != nil { t.Fatal( err ) }
	bob , err := CreateUser( target , "Bob" , RoleUser )
	if err != nil { t.Fatal( err ) }

	if err = SaveSudokuSettings( source , alice.ID , map[ string ]any{ "show_timer": true , "hint_level": float64( 3 ) } ); err != nil { t.Fatal( err ) }
	state := json.RawMessage( `{"v":1}` )
	SaveGame( source , alice.ID , &SavedGame{ ID: "d-2026-01-01-easy" , UpdatedAt: 2000 , State: state } , true )
	SaveGame( source , alice.ID , &SavedGame{ ID: "r-abc123-hard" , UpdatedAt: 500 , State: state } , false )
	result := SudokuResult{ GameID: "d-2026-01-01-easy" , Kind: "daily" , Difficulty: "easy" , Date: "2026-01-01" , Outcome: "solved" , Seconds: 60 , FinishedAt: 1_700_000_000_000 }
	if _ , err = AddSudokuResults( source , alice.ID , []SudokuResult{ result } ); err != nil { t.Fatal( err ) }
	// Bob already has a newer copy of one game and a result of his own.
	SaveGame( target , bob.ID , &SavedGame{ ID: "r-abc123-hard" , UpdatedAt: 900 , State: json.RawMessage( `{"v":"bobs"}` ) } , false )

	var bundle bytes.Buffer
	if err = ExportUserData( source , alice.ID , 0 , &bundle , func( manifest *TransferManifest ) {} ); err != nil { t.Fatal( err ) }
	report , err := ImportUserData( target , bob.ID , 0 , &bundle , TransferImportOptions{} )
	if err != nil { t.Fatal( err ) }
	counts := map[ string ]ImportedPart{}
	for _ , part := range report.Parts { counts[ part.Name ] = part }
	if counts[ "settings" ].Imported != 1 || counts[ "games" ].Imported != 1 || counts[ "games" ].Skipped != 1 || counts[ "results" ].Imported != 1 {
		t.Fatalf( "unexpected counts: %+v" , counts )
	}
	listed := map[ string ]bool{}
	for _ , part := range report.NotTransferred { listed[ part.Name ] = true }
	for _ , name := range []string{ "features" , "journal" , "visits" } {
		if listed[ name ] == false { t.Fatalf( "%s not listed as not transferred: %+v" , name , report.NotTransferred ) }
	}
	for _ , name := range []string{ "settings" , "games" , "results" } {
		if listed[ name ] { t.Fatalf( "%s was left behind" , name ) }
	}

	settings , _ := GetSudokuSettings( target , bob.ID )
	if settings == nil || settings.Values[ "show_timer" ] != true || settings.Values[ "hint_level" ] != float64( 3 ) { t.Fatalf( "settings: %+v" , settings )}
	games , _ := GetSavedGames( target , bob.ID )
	if len( games.Games ) != 2 || games.CurrentID != "d-2026-01-01-easy" || games.Games[ "d-2026-01-01-easy" ].UpdatedAt != 2000 { t.Fatalf( "games: %+v" , games ) }
	if string( games.Games[ "r-abc123-hard" ].State ) != `{"v":"bobs"}` { t.Fatalf( "Bob's newer copy was replaced: %s" , games.Games[ "r-abc123-hard" ].State ) }
	results , _ := GetSudokuResults( target , bob.ID )
	if len( results ) != 1 || results[ 0 ].GameID != result.GameID { t.Fatalf( "results: %+v" , results ) }

	// The source still has everything until the moved delete.
	if games , _ = GetSavedGames( source , alice.ID ); len( games.Games ) != 2 { t.Fatalf( "export changed the source: %+v" , games ) }
	if _ , err = DeleteMovedUser( source , alice.ID , 0 ); err != nil { t.Fatal( err ) }
	if settings , _ = GetSudokuSettings( source , alice.ID ); settings != nil { t.Fatalf( "settings left at the source: %+v" , settings ) }
	if games , _ = GetSavedGames( source , alice.ID ); len( games.Games ) != 0 { t.Fatalf( "games left at the source: %+v" , games ) }
	if results , _ = GetSudokuResults( source , alice.ID ); len( results ) != 0 { t.Fatalf( "results left at the source: %+v" , results ) }
	if _ , err = GetUser( source , alice.ID ); err == nil { t.Fatal( "the account was not deleted" ) }
	// Bob's copy is untouched by the delete at the source.
	if results , _ = GetSudokuResults( target , bob.ID ); len( results ) != 1 { t.Fatalf( "target results: %+v" , results ) }
}

func TestSudokuTransferRefusesABadGameID( t *testing.T ) {
	target := testStore( t )
	bob , _ := CreateUser( target , "Bob" , RoleUser )
	source := testStore( t )
	alice , _ := CreateUser( source , "Alice" , RoleUser )
	// A game id the game would never make is written straight to the bucket.
	SaveGame( source , alice.ID , &SavedGame{ ID: "not-a-game" , UpdatedAt: 1 , State: json.RawMessage( `{"v":1}` ) } , false )
	var bundle bytes.Buffer
	if err := ExportUserData( source , alice.ID , 0 , &bundle , func( manifest *TransferManifest ) {} ); err != nil { t.Fatal( err ) }
	if _ , err := ImportUserData( target , bob.ID , 0 , &bundle , TransferImportOptions{} ); err == nil { t.Fatal( "a bad game id was imported" ) }
	if games , _ := GetSavedGames( target , bob.ID ); len( games.Games ) != 0 { t.Fatalf( "a refused import left games: %+v" , games ) }
}
