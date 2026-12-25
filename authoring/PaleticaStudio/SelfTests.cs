using System.Windows;
using System.Windows.Media;
using PaleticaStudio.Core;
namespace PaleticaStudio;

static class SelfTests
{
    public static async Task Run(string output,string? sourcePath)
    {
        Directory.CreateDirectory(output);var checks=new List<string>();
        void Check(bool condition,string name){if(!condition)throw new InvalidOperationException(name);checks.Add(name);}
        void Reject(Action action,string name){try{action();}catch{checks.Add(name);return;}throw new InvalidOperationException("Not rejected: "+name);}
        var fixture=MakeImage();var shifted=Imaging.Pixels(Imaging.Crop(fixture,new CropBox(60,0,384)));
        Check(shifted.Width==384&&shifted.Height==384&&shifted.Bgra[1]==73,"non-square image crop offset");
        Reject(()=>Imaging.Crop(fixture,new CropBox(100,0,400)),"out-of-bounds crop rejected");
        var transparent=Imaging.FromPixels(new ImagePixels(1,1,[0,0,0,0]));
        Check(Imaging.Pixels(Imaging.Decode(Imaging.Png(transparent))).Bgra.Take(4).All(c=>c==255),"transparent input composited on white");
        var metadata=new System.Windows.Media.Imaging.BitmapMetadata("jpg");metadata.SetQuery("/app1/ifd/{ushort=274}",(ushort)6);
        var encoder=new System.Windows.Media.Imaging.JpegBitmapEncoder();encoder.Frames.Add(System.Windows.Media.Imaging.BitmapFrame.Create(fixture,null,metadata,null));
        string jpeg=Path.Combine(output,"orientation.jpg");using(var file=File.Create(jpeg))encoder.Save(file);var rotated=Imaging.Load(jpeg);
        Check(rotated.PixelWidth==fixture.PixelHeight&&rotated.PixelHeight==fixture.PixelWidth,"JPEG EXIF orientation normalized");
        var catalog=new RecipeCatalog();Check(catalog.Rows.Count==1889,"embedded 1889 exact recipes");
        Check(catalog.Rows.All(r=>PaintMixer.MixHex(r.Pigments,r.Portions)==r.Hex),"KM model reproduces all 1889 CSV colours byte-for-byte");
        Check(PaintMixer.MixHex(["white","black"],[29,1])=="#D9D9DA"&&PaintMixer.MixHex(["white","black"],[1,29])=="#272729","neutral white-black control mixtures");
        Reject(()=>PaintMixer.MixHex(["white","black"],[30,1]),"mixer rejects more than 30 portions");
        CheckNeutralRecipes(catalog,Check);
        Check(Math.Abs(ColourScience.DeltaE(new(50,2.6772,-79.7751),new(50,0,-82.7485))-2.0425)<.0001,"CIEDE2000 reference");
        Reject(()=>RecipeCatalog.ParseCsv("HEX,pigments,recipe\n#FFFFFF,white black,1 -2","invalid.csv"),"invalid CSV rejected");
        var bitmap=sourcePath!=null?Imaging.Load(sourcePath):MakeImage();var crop=new CropBox(0,0,Math.Min(bitmap.PixelWidth,bitmap.PixelHeight));
        var image=Imaging.Crop(bitmap,crop,384);var pixels=Imaging.Pixels(image);var options=new EditorOptions{Number=7,Id="studio_test_007",ColourCount=10,AnalysisSide=0,MinArea=160};
        var draft=await Task.Run(()=>Analyzer.Generate(pixels,options,catalog,[],null,CancellationToken.None));
        Check(draft.Regions.Count is >0 and <=254,"native region count");Check(Storage.Validate(draft,options,catalog).Count==0,"native bundle valid");
        Check(draft.Palette.All(s=>catalog.Contains(s.Recipe)&&Difficulty.For(7).Allows(s.Recipe,7)),"recipe provenance and difficulty");
        // Test the shared contour partition at interior points, including holes.
        int holes=0,overlaps=0;var collision=new List<object>();var polygons=draft.Regions.Select(r=>Polygons(r.D)).ToArray();
        for(int y=5;y<1000;y+=17)for(int x=5;x<1000;x+=17)
        {
            var point=new Point(x+.173,y+.291);int count=polygons.Count(polys=>Contains(polys,point));if(count==0)holes++;if(count>1){overlaps++;collision.Add(new{x=point.X,y=point.Y,owners=draft.Regions.Where((r,i)=>Contains(polygons[i],point)).Select(r=>r.Id).ToArray()});}
        }
        File.WriteAllBytes(Path.Combine(output,"diagnostic.json"),Storage.DrawingBytes(draft));File.WriteAllText(Path.Combine(output,"collisions.json"),JsonSerializer.Serialize(collision,Storage.Json));
        Check(holes==0&&overlaps==0,$"shared contours cover square without overlaps ({holes}/{overlaps})");
        var patch=draft.Patches.OrderByDescending(p=>p.Pixels.Length).First();var edited=draft.CopyForUndo();edited.Overrides.Add(new(){Pixels=(int[])patch.Pixels.Clone(),Angle=73,Width=9.5});Vectorizer.Rebuild(edited,options,CancellationToken.None);
        Check(edited.Regions.Any(r=>r.Id.StartsWith("patch_")&&r.Angle==73&&r.Width==9.5),"manual angle and width survive vectorization");
        var project=new ProjectFile{SourceName="test.png",ImagePng=Imaging.Png(bitmap),Crop=crop,WorkCrop=crop,WorkSide=edited.Side,Options=options,ActiveOptions=options,Labels=edited.Labels,Palette=edited.Palette,Overrides=edited.Overrides,ImportedRecipes=catalog.ProjectRecipes(edited.Palette)};
        string path=Path.Combine(output,"test.paletica-project");Storage.SaveProject(path,project);var loaded=Storage.LoadProject(path);
        var reopenedCatalog=new RecipeCatalog();reopenedCatalog.Import(loaded.ImportedRecipes);
        Check(loaded.Palette.All(s=>reopenedCatalog.Contains(s.Recipe)),"calculated mixtures travel with project as imported recipes");
        var restored=new Draft{Side=loaded.WorkSide,Labels=loaded.Labels,Palette=loaded.Palette,Overrides=loaded.Overrides,SourceLabs=Analyzer.SourceLabs(Imaging.Pixels(Imaging.Crop(Imaging.Decode(loaded.ImagePng),loaded.WorkCrop!,loaded.WorkSide)),CancellationToken.None)};
        Vectorizer.Rebuild(restored,loaded.ActiveOptions!,CancellationToken.None);Check(Storage.DrawingBytes(edited).SequenceEqual(Storage.DrawingBytes(restored)),"project round-trip exact native drawing");
        string bundle=Path.Combine(output,"bundle");Storage.ExportFolder(bundle,restored,options,catalog);Storage.ExportZip(Path.Combine(output,"level.zip"),restored,options,catalog);File.WriteAllBytes(Path.Combine(output,"preview.png"),Imaging.Png(Storage.Render(restored)));
        Reject(()=>Storage.ExportFolder(bundle,restored,options,catalog),"nonempty catalogue protected");
        var bad=draft.CopyForUndo();bad.Regions=draft.Regions;bad.Palette[1].Recipe=bad.Palette[0].Recipe;Check(Storage.Validate(bad,options,catalog).Any(s=>s.Contains("ΔE")),"indistinguishable colours block export");
        var merged=draft.CopyForUndo();Analyzer.MergeColour(merged,0,1);Vectorizer.Rebuild(merged,options,CancellationToken.None);Check(Storage.Validate(merged,options,catalog).Count==0,"merge keeps native contract");
        var firstOptions=options.Copy();firstOptions.Number=1;firstOptions.Id="studio_test_001";firstOptions.ColourCount=6;
        var first=await Task.Run(()=>Analyzer.Generate(pixels,firstOptions,catalog,[],null,CancellationToken.None));Check(Storage.Validate(first,firstOptions,catalog).Count==0&&first.Palette.All(s=>s.Recipe.Portions.Sum()<=30),"schema limits also apply at level one");
        Storage.ExportFolder(Path.Combine(output,"first"),first,firstOptions,catalog);
        Reject(()=>Analyzer.Generate(pixels,options,catalog,[],null,new CancellationToken(true)),"cancellation honored");
        var small=Imaging.Pixels(Imaging.Crop(bitmap,crop,128));
        var eligible=catalog.Eligible(1);Check(eligible.Any(r=>r.Pigments.Length==2)&&eligible.Any(r=>r.Pigments.Length==4),"two-to-five pigments independent of level number");
        Check(new[]{1,3,7,8,13,21}.All(n=>Difficulty.For(n).MaxColours==50&&catalog.Eligible(n).Select(r=>r.Hex).SequenceEqual(eligible.Select(r=>r.Hex))),"50-colour limit and identical recipe access at every number");
        Reject(()=>Analyzer.Generate(small,new EditorOptions{ColourCount=51},catalog,[],null,CancellationToken.None),"more than 50 colours rejected");
        var fiftyOptions=options.Copy();fiftyOptions.Number=1;fiftyOptions.Id="fifty_colours";fiftyOptions.ColourCount=50;fiftyOptions.SmoothIterations=0;fiftyOptions.ContourTolerance=0;fiftyOptions.AutoDirection=false;fiftyOptions.MinArea=0;
        var fiftyImage=MakePaletteGrid(eligible,out var fiftySeeds);
        var fifty=await Task.Run(()=>Analyzer.Generate(fiftyImage,fiftyOptions,catalog,fiftySeeds,null,CancellationToken.None));
        Check(fifty.Palette.Count==50&&Storage.Validate(fifty,fiftyOptions,catalog).Count==0,$"exactly 50 real colours generated and exported at level one: {fifty.Palette.Count}; "+string.Join("; ",Storage.Validate(fifty,fiftyOptions,catalog)));
        Storage.ExportFolder(Path.Combine(output,"fifty"),fifty,fiftyOptions,catalog);
        CheckObjectContours(checks);CheckBrushWidths(catalog,checks);
        var locked=draft.Palette.Take(2).Select(s=>s.Copy()).ToArray();foreach(var swatch in locked)swatch.Locked=true;
        var withLocks=await Task.Run(()=>Analyzer.Generate(small,options,catalog,locked,null,CancellationToken.None));
        Check(locked.All(s=>withLocks.Palette.Any(t=>t.Locked&&t.Hex==s.Hex)),"locked mixtures preserved");
        var invalid=project.Options.Copy();invalid.ContourTolerance=double.NaN;
        Reject(()=>JsonSerializer.Serialize(invalid,Storage.Json),"nonfinite settings rejected");
        await GitSelfTests.Run(output,draft,options,catalog,checks);
        File.WriteAllText(Path.Combine(output,"checks.json"),JsonSerializer.Serialize(new{checks,source=sourcePath,side=draft.Side,colours=draft.Palette.Count,regions=draft.Regions.Count},Storage.Json));
    }
    static void CheckNeutralRecipes(RecipeCatalog catalog,Action<bool,string> check)
    {
        var recipes=catalog.Eligible(7);
        foreach(var (hex,maxError) in new[]{("#6C6C6C",2.0),("#B0B0B0",2.0),("#242A25",3.0),("#425053",2.0),("#E9E5D9",8.0),("#161511",6.0)})
        {
            var source=ColourScience.ToLab(hex);
            var match=PaletteBuilder.Assign([new(source,1000)],recipes,[],CancellationToken.None).Single();
            double chroma=Math.Sqrt(match.Recipe.Lab.A*match.Recipe.Lab.A+match.Recipe.Lab.B*match.Recipe.Lab.B);
            check(match.Error<maxError&&chroma<12,$"neutral/dark source {hex} stays muted: {match.Hex}, DE={match.Error:F2}");
            check(catalog.Contains(match.Recipe)&&PaintMixer.MixHex(match.Recipe.Pigments,match.Recipe.Portions)==match.Hex,$"calculated recipe {hex} has a matching real target");
            check(!catalog.Contains(match.Recipe with { Hex="#010203",Source=PaintMixer.Source }),"forged calculated target rejected: "+hex);
        }
        check(recipes.Any(r=>r.Pigments.Length==5),"five-paint mixtures available without CSV import");
    }
    static void CheckObjectContours(List<string> checks)
    {
        var draft=new Draft{Palette=[new(){},new() ]};
        foreach(var (d,c) in new[]{("M0 0L500 0L500 1000L0 1000Z",0),("M500 0L1000 0L1000 1000L500 1000Z",0)})
        {var g=Geometry.Parse(d);g.Freeze();draft.Regions.Add(new(){D=d,Colour=c,Geometry=g});}
        var outline=PreviewGeometry.Outlines(draft)[0];var pen=new Pen(System.Windows.Media.Brushes.Black,1);
        if(outline.StrokeContains(pen,new Point(500,500))||!outline.StrokeContains(pen,new Point(0,500)))throw new InvalidOperationException("Object contours contain an internal brush seam.");
        checks.Add("object contours omit internal brush boundaries");
    }
    static void CheckBrushWidths(RecipeCatalog catalog,List<string> checks)
    {
        int n=96;var labels=new byte[n*n];var labs=new Lab[n*n];
        for(int y=0;y<n;y++)for(int x=0;x<n;x++)
        {
            int p=y*n+x;if((x>=12&&x<52&&y>=12&&y<62)||(x>=29&&x<32&&y>=62&&y<85)||(x>=75&&x<78&&y>=30&&y<39))labels[p]=1;
            labs[p]=new(30+x*.35,y*.4,Math.Sin(y*.1)*15+x*.25);
        }
        var eligible=catalog.Eligible(1);var recipe=eligible.First();var other=eligible.First(r=>ColourScience.DeltaE(recipe.Lab,r.Lab)>20);
        var draft=new Draft{Side=n,Labels=labels,SourceLabs=labs,Palette=[new(){Id="a",Recipe=recipe},new(){Id="b",Recipe=other}]};
        var options=new EditorOptions{SmoothIterations=0,ContourTolerance=0};Vectorizer.Rebuild(draft,options,CancellationToken.None);
        var objects=draft.Patches.Where(p=>p.Colour==1).OrderByDescending(p=>p.Pixels.Length).ToArray();
        foreach(var patch in objects)if(patch.Pixels.Select(p=>draft.Regions[draft.RegionIds[p]].Width).Distinct().Count()!=1)throw new InvalidOperationException("A connected colour patch has inconsistent widths.");
        double big=draft.Regions[draft.RegionIds[objects[0].Anchor]].Width,small=draft.Regions[draft.RegionIds[objects[^1].Anchor]].Width;
        if(big<=small)throw new InvalidOperationException("The thin isolated detail does not get a smaller brush.");
        if(objects[0].Pixels.Select(p=>draft.Regions[draft.RegionIds[p]].Angle).Distinct().Count()<2)throw new InvalidOperationException("Width test did not exercise different angles.");
        var shapes=draft.Regions.Select(r=>Polygons(r.D)).ToArray();
        for(int y=2;y<n;y+=5)for(int x=2;x<n;x+=5)
        {
            int p=y*n+x;var point=new Point((x+.5)*1000/n,(y+.5)*1000/n);int owner=Enumerable.Range(0,shapes.Length).LastOrDefault(i=>Contains(shapes[i],point),-1);
            if(owner<0||draft.Regions[owner].Colour!=draft.Labels[p])throw new InvalidOperationException("Native contour colour does not match the source label map.");
        }
        checks.Add("native contours match source colour map");checks.Add("connected same-colour elements keep one width across different angles");checks.Add("small isolated detail uses a thinner brush");
        var view=new PaleticaStudio.Views.ResultView();view.SetContent(draft,null);view.SelectColour(1);
        if(view.SelectedColour!=1||view.SelectedPixelCount!=objects.Sum(p=>p.Pixels.Length))throw new InvalidOperationException("Colour selection misses a connected element.");
        view.SelectPixels(objects[^1].Pixels);if(view.SelectedColour!=-1||view.SelectedPixelCount!=objects[^1].Pixels.Length)throw new InvalidOperationException("Patch selection has wrong extent.");
        view.ClearSelection();if(view.SelectedPixelCount!=0)throw new InvalidOperationException("Selection was not cleared.");checks.Add("colour and patch selection cover the expected pixels");
    }
    static ImagePixels MakePaletteGrid(List<Recipe> recipes,out Swatch[] seeds)
    {
        var chosen=new List<Recipe>{recipes[0]};while(chosen.Count<50)
        {
            var next=recipes.Where(r=>!chosen.Contains(r)).MaxBy(r=>chosen.Min(c=>ColourScience.DeltaE(c.Lab,r.Lab)))!;
            if(chosen.Min(c=>ColourScience.DeltaE(c.Lab,next.Lab))<=3)throw new InvalidOperationException("Not enough separated recipes for 50-colour fixture.");chosen.Add(next);
        }
        seeds=chosen.Select((r,i)=>new Swatch{Id=$"grid_{i}",Recipe=r,SourceLab=r.Lab,Locked=true}).ToArray();
        int n=200;var bytes=new byte[n*n*4];for(int y=0;y<n;y++)for(int x=0;x<n;x++)
        {
            var hex=chosen[y/40*10+x/20].Hex;int p=(y*n+x)*4;bytes[p]=Convert.ToByte(hex[5..7],16);bytes[p+1]=Convert.ToByte(hex[3..5],16);bytes[p+2]=Convert.ToByte(hex[1..3],16);bytes[p+3]=255;
        }
        return new(n,n,bytes);
    }
    static List<Vec[]> Polygons(string d)=>d.Split('Z',StringSplitOptions.RemoveEmptyEntries).Select(path=>
    {
        var values=System.Text.RegularExpressions.Regex.Matches(path,@"-?\d+(?:\.\d+)?").Select(m=>double.Parse(m.Value,CultureInfo.InvariantCulture)).ToArray();
        return Enumerable.Range(0,values.Length/2).Select(i=>new Vec(values[i*2],values[i*2+1])).ToArray();
    }).ToList();
    static bool Contains(List<Vec[]> polygons,Point point)
    {
        bool inside=false;foreach(var poly in polygons)for(int i=0,j=poly.Length-1;i<poly.Length;j=i++)
        {var a=poly[i];var b=poly[j];if((a.Y>point.Y)!=(b.Y>point.Y)&&point.X<(b.X-a.X)*(point.Y-a.Y)/(b.Y-a.Y)+a.X)inside=!inside;}return inside;
    }
    static System.Windows.Media.Imaging.BitmapSource MakeImage()
    {
        int w=460,h=384;var bytes=new byte[w*h*4];for(int y=0;y<h;y++)for(int x=0;x<w;x++){int p=(y*w+x)*4;bytes[p]=(byte)(60+y*.35);bytes[p+1]=(byte)(55+x*.3);bytes[p+2]=(byte)(x<220?210:60);bytes[p+3]=255;}
        return Imaging.FromPixels(new(w,h,bytes));
    }
}
