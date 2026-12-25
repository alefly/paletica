using System.Diagnostics;
using System.Text.Json.Nodes;
using PaleticaStudio.Core;
namespace PaleticaStudio;

static class GitSelfTests
{
    public static async Task Run(string output,Draft draft,EditorOptions original,RecipeCatalog catalog,List<string> checks)
    {
        string root=Path.GetFullPath(Path.Combine(output,"git-tests"));Directory.CreateDirectory(root);string bare=Path.Combine(root,"origin.git"),seed=Path.Combine(root,"seed");Directory.CreateDirectory(seed);
        await Git(root,["init","--bare","--initial-branch=main",bare]);await Git(seed,["init","--initial-branch=main"]);
        await Git(seed,["config","user.name","Studio Test"]);await Git(seed,["config","user.email","studio@example.invalid"]);
        var options=original.Copy();options.Id="git_seed_001";options.Number=1;Storage.ExportFolder(Path.Combine(seed,"resources"),draft,options,catalog);File.WriteAllText(Path.Combine(seed,"notes.txt"),"Unrelated file\n");
        await Git(seed,["add","."]);await Git(seed,["commit","-m","Seed content"]);await Git(seed,["remote","add","origin",bare]);await Git(seed,["push","origin","main"]);
        string sessions=Path.Combine(root,"sessions");
        async Task<GitContentSession> Load(){var s=new GitContentSession(bare,sessions);await s.Load(CancellationToken.None);return s;}
        async Task<string> Send(GitContentSession s)=>await s.Publish("Studio Test","studio@example.invalid",CancellationToken.None);
        void Check(bool value,string name){if(!value)throw new InvalidOperationException(name);checks.Add(name);}
        async Task Reject(Func<Task> action,string name){try{await action();}catch{checks.Add(name);return;}throw new InvalidOperationException("Not rejected: "+name);}
        var session=await Load();string oldLevel=session.LevelData(options.Id).ToJsonString();byte[] oldImage=session.Drawing(session.Levels[0]);
        await session.PrepareArchive(options.Id,true,CancellationToken.None);Check(session.Prepared&&session.Levels[0].Archived,"Git archive has reviewable prepared changes");await Send(session);
        session=await Load();Check(session.Levels[0].Archived&&session.LevelData(options.Id).ToJsonString()==oldLevel&&session.Drawing(session.Levels[0]).SequenceEqual(oldImage),"Git archive preserves published recipes and exact image bytes");
        var added=options.Copy();added.Id="git_added_002";added.Number=2;var bundle=Storage.Bundle(draft,added,catalog);var export=new GitExport(bundle.Manifest,bundle.Drawing);
        await session.PrepareExport(export,CancellationToken.None);await Send(session);session=await Load();Check(session.Levels.Count==2&&session.Levels.Any(l=>l.Id==added.Id)&&session.LevelData(options.Id).ToJsonString()==oldLevel,"Git export appends level without changing old content");
        await Reject(()=>session.PrepareExport(export,CancellationToken.None),"Git duplicate id rejected");
        await session.PrepareArchive(options.Id,false,CancellationToken.None);await Send(session);session=await Load();Check(!session.Levels.Single(l=>l.Id==options.Id).Archived,"Git restore keeps original identity");
        var stale=session;await stale.PrepareArchive(options.Id,true,CancellationToken.None);var racer=await Load();await racer.PrepareArchive(added.Id,true,CancellationToken.None);string racingCommit=await Send(racer);
        await Reject(async()=>{await Send(stale);},"Git concurrent main update rejected without force push");Check((await Git(bare,["rev-parse","main"])).Trim()==racingCommit,"Git race preserves remote head");
        session=await Load();await session.PrepareArchive(options.Id,true,CancellationToken.None);File.WriteAllText(Path.Combine(session.Folder,"notes.txt"),"Foreign edit\n");await Reject(async()=>{await Send(session);},"Git unrelated file change blocks commit");
        session=await Load();await session.PrepareArchive(options.Id,true,CancellationToken.None);
        string hook=Path.Combine(bare,"hooks","pre-receive");File.WriteAllText(hook,"#!/bin/sh\nexit 1\n",new UTF8Encoding(false));
        await Reject(async()=>{await Send(session);},"Git rejected push retains prepared commit for retry");string firstCommit=session.Commit;Check(firstCommit.Length==40,"Git retry keeps local commit");File.Delete(hook);string retry=await Send(session);Check(retry==firstCommit&&(await Git(bare,["rev-parse","main"])).Trim()==firstCommit,"Git retry sends same commit once");
        // Simulate interruption after commit but before recording its hash.
        var interrupted=await Load();await interrupted.PrepareArchive(options.Id,false,CancellationToken.None);
        await Git(interrupted.Folder,["add","--","resources/levels.json"]);await Git(interrupted.Folder,["-c","user.name=Studio Test","-c","user.email=studio@example.invalid","commit","-m",interrupted.Summary]);
        string recoveryCommit=(await Git(interrupted.Folder,["rev-parse","HEAD"])).Trim();Check(await Send(interrupted)==recoveryCommit,"Git interruption after commit recovers without duplicate commit");
        var preferences=new GitPreferences{Remote=bare};var oneClick=new GitPublication(preferences,Path.Combine(root,"one-click"));
        var configured=await oneClick.Load(CancellationToken.None);
        await Git(configured.Folder,["config","user.name","Existing Console Identity"]);await Git(configured.Folder,["config","user.email","console@example.invalid"]);
        var third=options.Copy();third.Id="one_click_003";third.Number=3;var thirdBytes=Storage.Bundle(draft,third,catalog);var thirdExport=new GitExport(thirdBytes.Manifest,thirdBytes.Drawing);
        var sent=await oneClick.Publish(thirdExport,CancellationToken.None);Check(!sent.AlreadyDone&&sent.Commit.Length==40,"one-click publication loads prepares commits and pushes");
        var actual=await Load();var same=actual.LevelData(third.Id);Check(same["id"]!.GetValue<string>()==third.Id&&same["number"]!.GetValue<int>()==third.Number&&same["image"]!["url"]!.GetValue<string>()=="images/"+third.Id+".json","one-click publication preserves editor id number and filename");
        Check((await Git(bare,["log","-1","--format=%an <%ae>","main"])).Trim()=="Existing Console Identity <console@example.invalid>","one-click publication reuses configured Git identity");
        string before=(await Git(bare,["rev-parse","main"])).Trim();var duplicate=await oneClick.Publish(thirdExport,CancellationToken.None);Check(duplicate.AlreadyDone&&(await Git(bare,["rev-parse","main"])).Trim()==before,"one-click repeated publication creates no duplicate commit");
        var conflict=third.Copy();conflict.Number=4;var conflictBytes=Storage.Bundle(draft,conflict,catalog);await Reject(async()=>{await oneClick.Publish(new(conflictBytes.Manifest,conflictBytes.Drawing),CancellationToken.None);},"one-click publication does not overwrite an existing id");
        var badNumber=third.Copy();badNumber.Id="keep_this_id";badNumber.Number=1;var badBytes=Storage.Bundle(draft,badNumber,catalog);await Reject(async()=>{await oneClick.Publish(new(badBytes.Manifest,badBytes.Drawing),CancellationToken.None);},"one-click publication does not silently change occupied editor number");
        await oneClick.Archive(third.Id,true,CancellationToken.None);actual=await Load();Check(actual.Levels.Single(l=>l.Id==third.Id).Archived,"one-click archive commits and pushes without another step");
        await oneClick.Archive(third.Id,false,CancellationToken.None);actual=await Load();Check(!actual.Levels.Single(l=>l.Id==third.Id).Archived&&actual.LevelData(third.Id).ToJsonString()==same.ToJsonString(),"one-click restore keeps original level data");
        var fourth=third.Copy();fourth.Id="one_click_004";fourth.Number=4;var fourthBytes=Storage.Bundle(draft,fourth,catalog);var fourthExport=new GitExport(fourthBytes.Manifest,fourthBytes.Drawing);
        var interruptedClick=new GitPublication(new GitPreferences{Remote=bare,Author="Studio Test",Email="studio@example.invalid"},Path.Combine(root,"one-click-retry"));
        File.WriteAllText(hook,"#!/bin/sh\nexit 1\n",new UTF8Encoding(false));await Reject(async()=>{await interruptedClick.Publish(fourthExport,CancellationToken.None);},"one-click failed push can be retried with the same button");string preparedCommit=interruptedClick.Session!.Commit;File.Delete(hook);var clickRetry=await interruptedClick.Publish(fourthExport,CancellationToken.None);Check(preparedCommit.Length==40&&clickRetry.Commit==preparedCommit,"one-click retry reuses previously created commit");
        var reorderClick=new GitPublication(new GitPreferences{Remote=bare,Author="Studio Test",Email="studio@example.invalid"},Path.Combine(root,"reorder"));
        var beforeOrder=await reorderClick.Load(CancellationToken.None);
        var originals=beforeOrder.Levels.ToDictionary(l=>l.Id,l=>(Level:beforeOrder.LevelData(l.Id),Drawing:beforeOrder.Drawing(l)));
        // The production preview path must work with frozen Geometry.Parse results.
        foreach(var level in beforeOrder.Levels)
        {
            var preview=GitPreview.Render(beforeOrder,level,240);var pixels=Imaging.Pixels(preview);
            Check(preview.IsFrozen&&preview.PixelWidth==240&&pixels.Bgra.Chunk(4).Select(p=>$"{p[2]:X2}{p[1]:X2}{p[0]:X2}").Distinct().Count()>1,"Git preview renders actual frozen geometry: "+level.Id);
        }
        File.WriteAllBytes(Path.Combine(output,"git-preview.png"),Imaging.Png(GitPreview.Render(beforeOrder,beforeOrder.Levels[0],500)));
        var reordered=await reorderClick.Reorder(options.Id,third.Id,1,3,CancellationToken.None);
        var afterOrder=await Load();
        Check(reordered.Commit.Length==40&&afterOrder.Levels.Single(l=>l.Id==options.Id).Number==3&&afterOrder.Levels.Single(l=>l.Id==third.Id).Number==1,"one-click reorder exchanges actual published numbers");
        foreach(var level in afterOrder.Levels)
        {
            var previous=originals[level.Id].Level.DeepClone();previous["number"]=level.Number;
            Check(JsonNode.DeepEquals(previous,afterOrder.LevelData(level.Id))&&originals[level.Id].Drawing.SequenceEqual(afterOrder.Drawing(level)),"reorder preserves id colours and exact image bytes: "+level.Id);
        }
        before=(await Git(bare,["rev-parse","main"])).Trim();
        var sameOrder=await reorderClick.Reorder(options.Id,third.Id,1,3,CancellationToken.None);
        Check(sameOrder.AlreadyDone&&(await Git(bare,["rev-parse","main"])).Trim()==before,"reorder retry does not swap numbers back");
        File.WriteAllText(hook,"#!/bin/sh\nexit 1\n",new UTF8Encoding(false));
        await Reject(async()=>{await reorderClick.Reorder(options.Id,third.Id,3,1,CancellationToken.None);},"reorder rejected push retains operation for retry");
        string reorderCommit=reorderClick.Session!.Commit;File.Delete(hook);
        var orderRetry=await reorderClick.Reorder(options.Id,third.Id,3,1,CancellationToken.None);
        Check(reorderCommit.Length==40&&orderRetry.Commit==reorderCommit,"reorder retry sends the same prepared commit");
        var concurrent=new GitPublication(new GitPreferences{Remote=bare,Author="Studio Test",Email="studio@example.invalid"},Path.Combine(root,"reorder-race"));
        await concurrent.Reorder(options.Id,added.Id,1,2,CancellationToken.None);
        string raceHead=(await Git(bare,["rev-parse","main"])).Trim();
        await Reject(async()=>{await reorderClick.Reorder(options.Id,third.Id,1,3,CancellationToken.None);},"stale reorder rejects changed numbers after concurrent publication");
        Check((await Git(bare,["rev-parse","main"])).Trim()==raceHead,"stale reorder preserves concurrent main");
        File.WriteAllText(Path.Combine(output,"git-test-origin.txt"),bare);
    }
    static async Task<string> Git(string directory,string[] args)
    {
        var start=new ProcessStartInfo("git"){WorkingDirectory=directory,UseShellExecute=false,CreateNoWindow=true,RedirectStandardOutput=true,RedirectStandardError=true};foreach(string arg in args)start.ArgumentList.Add(arg);
        using var process=Process.Start(start)!;var output=process.StandardOutput.ReadToEndAsync();var error=process.StandardError.ReadToEndAsync();await process.WaitForExitAsync();string stdout=await output,stderr=await error;if(process.ExitCode!=0)throw new IOException(stderr);return stdout;
    }
}
