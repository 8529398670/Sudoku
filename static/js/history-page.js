// The admin's Play history screen. At /admin/history it lists the players;
// at /admin/history/<id> it shows that player's games and visits, with a
// download for each game and for everything, and a link to each game's
// replay (replay.js). Every time on the screen is US Eastern, the same as in
// the downloads.
//
// The screen is opened by the "nav" event (nav.js), which fires on every
// change of address, so moving from one player to another reloads it.
const HistoryPage = {
  userId: null,
  games: [],
  visits: [],
  picked: null,   // the visit the games table is filtered to, or null
  turn: 0,        // each load's number, so an older answer arriving late is dropped

  ZONE: "America/New_York",
  PLAYER_PATH: /^\/admin\/history\/([0-9]{1,20})$/,

  init( me ) {
    Dom.get( "history-filter-clear" ).addEventListener( "click" , () => this.pick( null ) );
    window.addEventListener( "nav" , ( event ) => {
      if ( event.detail.screen === "history" ) this.open();
    } );
  },

  // The id the address names, "" for the player list, or null for an
  // address below /admin/history/ that is not an id.
  idFromPath() {
    const path = Nav.clean( window.location.pathname );
    if ( path === "/admin/history" ) return "";
    const match = this.PLAYER_PATH.exec( path );
    return match ? match[ 1 ] : null;
  },

  async open() {
    const id = this.idFromPath();
    this.turn += 1;
    this.picked = null;
    Dom.show( Dom.get( "history-filter" ) , false );
    const showPlayer = id !== null && id !== "";
    Dom.show( Dom.get( "history-players" ) , !showPlayer );
    Dom.show( Dom.get( "history-player" ) , showPlayer );
    if ( showPlayer ) {
      await this.loadPlayer( id );
      return;
    }
    if ( id === null ) App.showError( I18n.get( "history.load_failed" ) );
    await this.loadPlayers();
  },

  fail( error ) {
    App.showError( error && ( error.status === 401 || error.status === 403 ) ? I18n.get( "history.not_admin" ) : I18n.get( "history.load_failed" ) );
  },

  // --- the player list -----------------------------------------------------------

  async loadPlayers() {
    await Pager.load( "history-players-table" , "users" , ( offset ) => Api.listUsers( offset , {} ) , ( user ) => {
      const body = Dom.get( "history-players-table" ).querySelector( "tbody" );
      const path = "/admin/history/" + encodeURIComponent( user.id );
      body.appendChild( Dom.el( "tr" , { children: [
        Dom.el( "td" , { children: [ Dom.el( "a" , { text: user.display_name , attrs: { href: path } } ) ] } ),
        Dom.el( "td" , { text: I18n.get( "admin.role_" + user.role ) || user.role } ),
        Dom.el( "td" , { children: [
          Dom.el( "a" , { class: "btn btn-sm btn-outline-secondary" , text: I18n.get( "game_admin.history_button" ) , attrs: { href: path } } ),
        ] } ),
      ] } ) );
    } );
  },

  // --- one player ----------------------------------------------------------------

  async loadPlayer( id ) {
    const turn = this.turn;
    this.userId = id;
    Dom.text( Dom.get( "history-player-name" ) , "" );
    Dom.text( Dom.get( "history-totals" ) , "" );
    Dom.get( "history-download-all" ).setAttribute( "href" , Api.historyDownloadPath( id ) );
    Pager.reset( "history-games-table" );
    Pager.reset( "history-visits-table" );
    let games;
    let visits;
    try {
      [ games , visits ] = await Promise.all( [ Api.userSudokuGames( id ) , Api.userSudokuVisits( id ) ] );
    } catch ( error ) {
      if ( turn === this.turn ) this.fail( error );
      Pager.release( "history-games-table" );
      Pager.release( "history-visits-table" );
      return;
    }
    if ( turn !== this.turn ) return;
    this.games = games.games;
    this.visits = visits.visits;
    Dom.text( Dom.get( "history-player-name" ) , games.user.display_name );
    this.renderTotals();
    await this.renderVisits();
    await this.renderGames();
  },

  // --- formatting ----------------------------------------------------------------

  when( unixMs ) {
    if ( !unixMs ) return "";
    const parts = {};
    new Intl.DateTimeFormat( "en-US" , {
      timeZone: this.ZONE , year: "numeric" , month: "2-digit" , day: "2-digit",
      hour: "2-digit" , minute: "2-digit" , second: "2-digit" , hourCycle: "h23",
    } ).formatToParts( new Date( unixMs ) ).forEach( function ( part ) { parts[ part.type ] = part.value; } );
    return parts.year + "-" + parts.month + "-" + parts.day + " " + parts.hour + ":" + parts.minute + ":" + parts.second;
  },

  duration( ms ) {
    const seconds = Math.max( 0 , Math.floor( ms / 1000 ) );
    const hours = Math.floor( seconds / 3600 );
    const minutes = String( Math.floor( ( seconds % 3600 ) / 60 ) ).padStart( 2 , "0" );
    return hours + ":" + minutes + ":" + String( seconds % 60 ).padStart( 2 , "0" );
  },

  gameLabel( summary ) {
    const difficulty = I18n.get( "game.difficulty_" + summary.difficulty ) || summary.difficulty;
    const kind = summary.kind === "daily"
      ? I18n.format( "history.kind_daily" , { date: summary.date } )
      : I18n.get( "history.kind_random" );
    return difficulty + " · " + kind;
  },

  // --- drawing -------------------------------------------------------------------

  renderTotals() {
    const active = this.games.reduce( function ( total , game ) { return total + game.summary.active_ms; } , 0 );
    Dom.text( Dom.get( "history-totals" ) , I18n.format( "history.totals" , {
      games: this.games.length , visits: this.visits.length , time: this.duration( active ),
    } ) );
  },

  // The tables hold a whole list at once, so Pager fills them from one page
  // that has no next: the same empty row and phone labels as every table.
  renderVisits() {
    const body = Dom.get( "history-visits-table" ).querySelector( "tbody" );
    const toggle = ( visit ) => this.pick( this.picked === visit ? null : visit );
    return Pager.load( "history-visits-table" , "visits" , async () => ( { visits: this.visits , next: null } ) , ( visit ) => {
      body.appendChild( Dom.el( "tr" , {
        class: "user-select-none" + ( this.picked === visit ? " table-active" : "" ),
        attrs: { tabindex: "0" , title: visit.user_agent },
        on: {
          click: () => toggle( visit ),
          keydown: ( event ) => { if ( event.key === "Enter" ) toggle( visit ); },
        },
        children: [
          Dom.el( "td" , { class: "text-nowrap" , text: this.when( visit.started_at ) } ),
          Dom.el( "td" , { class: "text-nowrap" , text: this.when( visit.last_at ) } ),
          Dom.el( "td" , { text: this.duration( visit.last_at - visit.started_at ) } ),
          Dom.el( "td" , { text: visit.device } ),
          Dom.el( "td" , { text: String( visit.games.length ) } ),
          Dom.el( "td" , { text: String( visit.events ) } ),
        ],
      } ) );
    } );
  },

  async pick( visit ) {
    this.picked = visit;
    Dom.show( Dom.get( "history-filter" ) , visit !== null );
    if ( visit ) Dom.text( Dom.get( "history-filter-text" ) , I18n.format( "history.filtered" , { when: this.when( visit.started_at ) } ) );
    await this.renderVisits();
    await this.renderGames();
  },

  renderGames() {
    const body = Dom.get( "history-games-table" ).querySelector( "tbody" );
    const picked = this.picked;
    const games = this.games.filter( function ( game ) {
      return picked === null || picked.games.indexOf( game.summary.game_id ) !== -1;
    } );
    const tones = { solved: "success" , revealed: "warning" , playing: "secondary" };
    return Pager.load( "history-games-table" , "games" , async () => ( { games: games , next: null } ) , ( game ) => {
      const summary = game.summary;
      const finished = summary.outcome !== "playing";
      const moves = summary.placements + summary.candidate_edits + summary.erases;
      const label = this.gameLabel( summary );
      const replay = "/admin/replay/" + encodeURIComponent( this.userId ) + "/" + encodeURIComponent( summary.game_id );
      const first = game.link
        ? Dom.el( "a" , { text: label , attrs: { href: game.link , target: "_blank" , rel: "noopener" , title: summary.game_id } } )
        : Dom.el( "span" , { text: label , attrs: { title: summary.game_id } } );
      body.appendChild( Dom.el( "tr" , { children: [
        Dom.el( "td" , { children: [ first ] } ),
        Dom.el( "td" , { class: "text-nowrap" , text: this.when( summary.first_at ) } ),
        Dom.el( "td" , { class: "text-nowrap" , text: finished ? this.when( game.ended_at ) : "" } ),
        Dom.el( "td" , { children: [ Dom.badge( I18n.get( "history.status." + summary.outcome ) , tones[ summary.outcome ] || "secondary" ) ] } ),
        Dom.el( "td" , { text: this.duration( summary.active_ms ) } ),
        Dom.el( "td" , { text: this.duration( game.wall_ms ) } ),
        Dom.el( "td" , { text: String( summary.mistakes ) } ),
        Dom.el( "td" , { text: String( summary.hints_requested ) } ),
        Dom.el( "td" , { text: String( moves ) } ),
        Dom.el( "td" , { children: [ Dom.rowActions( label , [
          Dom.el( "a" , { class: "btn btn-sm btn-primary" , text: I18n.get( "history.open_button" ) , attrs: { href: replay } } ),
          Dom.el( "a" , { class: "btn btn-sm btn-outline-secondary" , text: I18n.get( "history.download_button" ) , attrs: { href: Api.historyDownloadPath( this.userId , summary.game_id ) , download: "" } } ),
        ] ) ] } ),
      ] } ) );
    } );
  },
};
