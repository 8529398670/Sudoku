// The game's calls to the server, added to Api (api.js), plus the one
// I18n helper the game's text needs. sync.js, journal.js, play.js and the
// admin's history screens are the callers.
I18n.format = function ( key , params ) {
  // get() with {placeholders} filled in: format( "hints.naked_single" ,
  // { row: 3 , col: 4 } ). An unknown placeholder is left as written, so a
  // typo in language.yaml shows up on screen instead of vanishing.
  return this.get( key ).replace( /\{(\w+)\}/g , function ( match , name ) {
    return params && params[ name ] != null ? String( params[ name ] ) : match;
  } );
};

Object.assign( Api , {
  // Whether a failed call is worth sending again. A network failure, a
  // server error, a timeout or "too many requests" will pass; any other
  // refusal (a bad body, signed out, forbidden) will be the same next time.
  isRetryable( error ) {
    const status = error && error.status;
    return !status || status >= 500 || status === 429 || status === 408;
  },

  // Every row of a paged list route, following next until the last page.
  async allPages( path , rows ) {
    const all = [];
    let offset = 0;
    let first = null;
    for ( ;; ) {
      const page = await this.request( path + ( path.indexOf( "?" ) === -1 ? "?" : "&" ) + "limit=1000&offset=" + offset );
      if ( first === null ) first = page;
      ( page[ rows ] || [] ).forEach( function ( row ) { all.push( row ); } );
      if ( page.next == null ) break;
      offset = page.next;
    }
    first[ rows ] = all;
    return first;
  },

  // A signed-in player's storage. sync.js is the only caller.
  sudokuSettings()             { return this.request( "/api/sudoku/settings" ); },
  saveSudokuSettings( values ) {
    // dark_mode was the game's own theme switch; the Appearance screen owns
    // themes now, and the server refuses a name it does not know.
    const kept = Object.assign( {} , values );
    delete kept.dark_mode;
    return this.post( "/api/sudoku/settings" , { settings: kept } );
  },
  sudokuGames()                { return this.allPages( "/api/sudoku/games" , "games" ); },
  saveSudokuGame( entry , makeCurrent , keepalive ) {
    return this.post( "/api/sudoku/games" , {
      id: entry.id , updated_at: entry.updated_at , state: entry.state , make_current: makeCurrent,
    } , { keepalive: keepalive } );
  },
  sudokuResults()              { return this.allPages( "/api/sudoku/results" , "results" ); },
  addSudokuResults( results )  { return this.post( "/api/sudoku/results" , { results: results } ); },
  sudokuFeatures()             { return this.request( "/api/sudoku/features" ); },
  // journal.js is the only caller.
  saveJournal( sessionId , gameId , events , keepalive ) {
    return this.post( "/api/sudoku/journal" , { session_id: sessionId , game_id: gameId , events: events } , { keepalive: keepalive } );
  },

  // The admin's side: a player's game features and play history.
  userSudokuFeatures( userId )          { return this.request( "/api/admin/users/" + userId + "/sudoku/features" ); },
  setUserSudokuFeatures( userId , change ) { return this.post( "/api/admin/users/" + userId + "/sudoku/features" , change ); },
  userSudokuGames( userId )             { return this.allPages( "/api/admin/users/" + userId + "/sudoku/games" , "games" ); },
  userSudokuVisits( userId )            { return this.allPages( "/api/admin/users/" + userId + "/sudoku/visits" , "visits" ); },
  userJournal( userId , gameId ) {
    return this.request( "/api/admin/users/" + userId + "/sudoku/games/" + encodeURIComponent( gameId ) );
  },
  historyDownloadPath( userId , gameId ) {
    const base = "/api/admin/users/" + userId + "/sudoku";
    return gameId ? base + "/games/" + encodeURIComponent( gameId ) + "/download" : base + "/download";
  },
} );
